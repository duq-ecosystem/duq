package link_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

var alphaKey = strings.Repeat("a1", 32)

// named returns the node name text.
func named(t *testing.T, text string) nodes.Name {
	t.Helper()
	name, err := nodes.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// core is the link served as the core serves it, on a store that holds the hash of alphaKey under node/alpha, and the
// stub a node opens its tunnel with.
type core struct {
	link *link.Link
	stub tunnelpb.TunnelServiceClient
}

func newCore(t *testing.T) core {
	t.Helper()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l := link.New(store)
	server := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	server.RegisterService(l.Service())
	listener := bufconn.Listen(1 << 20)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	conn, err := grpc.NewClient("passthrough:///core",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		server.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	return core{link: l, stub: tunnelpb.NewTunnelServiceClient(conn)}
}

// unswitched is the service of a node the test serves over its tunnel that serves no switch: it tells its acceptance
// to the test and answers the information request with alpha and version.
type unswitched struct {
	nodev1.UnimplementedNodeServiceServer
	version  string
	accepted chan struct{}
}

func (n *unswitched) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	n.accepted <- struct{}{}
	return &nodev1.AcceptedResponse{}, nil
}

func (n *unswitched) Info(context.Context, *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	return &nodev1.InfoResponse{Name: "alpha", Version: n.version}, nil
}

// node is the service of a node the test serves over its tunnel where the node of internal/node cannot give the case:
// unswitched that also tells each switch to the test and answers it, when block is set, once it is closed. The node
// of internal/node is joined to the link in its tests.
type node struct {
	unswitched
	block chan struct{}
	asked chan string
}

func newNode(version string) *node {
	return &node{unswitched: unswitched{version: version, accepted: make(chan struct{}, 2)}, asked: make(chan string, 2)}
}

func (n *node) SwitchEngine(_ context.Context, r *nodev1.SwitchEngineRequest) (*nodev1.SwitchEngineResponse, error) {
	n.asked <- r.GetRequestId() + " " + r.GetEngine()
	if n.block != nil {
		<-n.block
	}
	return &nodev1.SwitchEngineResponse{}, nil
}

// session is one tunnel a node opened: ended receives the end of its serving, close ends it from the node's side.
type session struct {
	ended <-chan error
	close context.CancelFunc
}

// open serves n over a tunnel opened to c as the node name with key, until the test ends.
func (c core) open(t *testing.T, name, key string, n nodev1.NodeServiceServer) session {
	t.Helper()
	server := grpctunnel.NewReverseTunnelServer(c.stub)
	nodev1.RegisterNodeServiceServer(server, n)
	ctx, cancel := context.WithCancel(
		metadata.AppendToOutgoingContext(t.Context(), tunnel.NameHeader, name, tunnel.KeyHeader, tunnel.KeyScheme+key))
	t.Cleanup(cancel)
	ended := make(chan error, 1)
	go func() {
		_, err := server.Serve(ctx)
		ended <- err
	}()
	return session{ended: ended, close: cancel}
}

func TestATunnelWithAWrongKeyAnUnknownNameOrAnInvalidNameIsRefusedBeforeItOpens(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := newNode("R")
	for _, opened := range []struct {
		name, key string
		// asked is the name the link is then asked for: the zero name for a text that is none.
		asked nodes.Name
	}{
		{name: "alpha", key: strings.Repeat("0", 64), asked: named(t, "alpha")},
		{name: "beta", key: alphaKey, asked: named(t, "beta")},
		{name: "Alpha.1", key: alphaKey},
	} {
		if err := <-c.open(t, opened.name, opened.key, n).ended; status.Code(err) != codes.Unauthenticated {
			t.Errorf("the tunnel of %s ends with %v; want the code %v", opened.name, err, codes.Unauthenticated)
		}
		if version, err := c.link.Version(t.Context(), opened.asked, "0123"); !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("Version(%q, %q) = %q, %v; want %v", opened.asked, "0123", version, err, nodes.ErrNotConnected)
		}
	}
	if len(n.accepted) != 0 {
		t.Errorf("the node was told Accepted %d times; want none for a refused tunnel", len(n.accepted))
	}
}

// TestANodeThatDisconnectedIsNotConnected runs in a bubble, whose Wait lets the core see the end of the tunnel.
func TestANodeThatDisconnectedIsNotConnected(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newCore(t)
		n := newNode("R")
		opened := c.open(t, "alpha", alphaKey, n)
		<-n.accepted
		opened.close()
		if err := <-opened.ended; status.Code(err) != codes.Canceled {
			t.Errorf("the tunnel ends with %v; want the code %v of its close by the node", err, codes.Canceled)
		}
		synctest.Wait()
		if version, err := c.link.Version(t.Context(), named(t, "alpha"), "0123"); !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("Version(%q, %q) of a disconnected node = %q, %v; want %v", "alpha", "0123", version, err, nodes.ErrNotConnected)
		}
	})
}

func TestASecondTunnelOfANameClosesTheFirst(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	first, second := newNode("R1"), newNode("R2")
	opened := c.open(t, "alpha", alphaKey, first)
	<-first.accepted
	c.open(t, "alpha", alphaKey, second)
	<-second.accepted
	if err := <-opened.ended; err != nil {
		t.Errorf("the first tunnel ends with %v; want nil, its close", err)
	}
	if version, err := c.link.Version(t.Context(), named(t, "alpha"), "0123"); err != nil || version != "R2" {
		t.Errorf("Version(%q, %q) = %q, %v; want the version %q of the second node, nil", "alpha", "0123", version, err, "R2")
	}
}

func TestARequestWaitingWhenTheTunnelEndsFailsAsDisconnected(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := newNode("R")
	n.block = make(chan struct{})
	t.Cleanup(func() { close(n.block) })
	opened := c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	answer := make(chan error, 1)
	go func() { answer <- c.link.SwitchEngine(t.Context(), named(t, "alpha"), "0123", "two") }()
	<-n.asked
	opened.close()
	var remote *nodes.RemoteError
	if err := <-answer; !errors.As(err, &remote) || remote.Cause != "node disconnected" {
		t.Errorf("SwitchEngine(%q, %q, %q) = %v; want a *nodes.RemoteError with the cause %q", "alpha", "0123", "two", err, "node disconnected")
	}
}

func TestACallTheNodeDoesNotServeIsTheNodesAnswerNotADisconnect(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := &unswitched{version: "R", accepted: make(chan struct{}, 1)}
	c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	err := c.link.SwitchEngine(t.Context(), named(t, "alpha"), "0123", "two")
	var remote *nodes.RemoteError
	if !errors.As(err, &remote) || !strings.Contains(remote.Cause, "not implemented") || remote.Cause == "node disconnected" {
		t.Errorf("SwitchEngine(%q, %q, %q) of a node that does not serve it = %v; want a *nodes.RemoteError whose text "+
			"holds %q", "alpha", "0123", "two", err, "not implemented")
	}
	if version, err := c.link.Version(t.Context(), named(t, "alpha"), "0123"); err != nil || version != "R" {
		t.Errorf("Version(%q, %q) after it = %q, %v; want %q, nil", "alpha", "0123", version, err, "R")
	}
}
