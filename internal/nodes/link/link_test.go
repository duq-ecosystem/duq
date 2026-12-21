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
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

var alphaKey = strings.Repeat("a1", 32)

func TestLinkKeepsTheContract(t *testing.T) {
	t.Parallel()
	nodestest.Contract(t, func(*testing.T) nodes.Nodes { return link.New(secretstest.New()) })
}

// core is the link served as the core serves it, on a store that holds the hash of alphaKey under node/alpha, and the
// stub a node opens its tunnel with.
type core struct {
	link *link.Link
	stub tunnelpb.TunnelServiceClient
}

func newCore(t *testing.T) core {
	t.Helper()
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), nodes.KeyHash(alphaKey)); err != nil {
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

// node is the service of a node the test serves over its tunnel: it tells each call to the test, answers the
// information request with alpha and version, and the switch with failure, or, when block is set, once it is closed.
type node struct {
	nodev1.UnimplementedNodeServiceServer
	version  string
	failure  error
	block    chan struct{}
	accepted chan struct{}
	asked    chan string
}

func newNode(version string) *node {
	return &node{version: version, accepted: make(chan struct{}, 2), asked: make(chan string, 2)}
}

func (n *node) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	n.accepted <- struct{}{}
	return &nodev1.AcceptedResponse{}, nil
}

func (n *node) Info(_ context.Context, r *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	n.asked <- r.GetRequestId()
	return &nodev1.InfoResponse{Name: "alpha", Version: n.version}, nil
}

func (n *node) SwitchEngine(_ context.Context, r *nodev1.SwitchEngineRequest) (*nodev1.SwitchEngineResponse, error) {
	n.asked <- r.GetRequestId() + " " + r.GetEngine()
	if n.block != nil {
		<-n.block
	}
	return &nodev1.SwitchEngineResponse{}, n.failure
}

// tunnel is one tunnel a node opened: ended receives the end of its serving, close ends it from the node's side.
type tunnel struct {
	ended <-chan error
	close context.CancelFunc
}

// open serves n over a tunnel opened to c as the node name with key, until the test ends.
func (c core) open(t *testing.T, name, key string, n *node) tunnel {
	t.Helper()
	server := grpctunnel.NewReverseTunnelServer(c.stub)
	nodev1.RegisterNodeServiceServer(server, n)
	ctx, cancel := context.WithCancel(
		metadata.AppendToOutgoingContext(t.Context(), nodes.NameHeader, name, nodes.KeyHeader, nodes.KeyScheme+key))
	t.Cleanup(cancel)
	ended := make(chan error, 1)
	go func() {
		_, err := server.Serve(ctx)
		ended <- err
	}()
	return tunnel{ended: ended, close: cancel}
}

func TestAnAcceptedTunnelIsToldToTheNode(t *testing.T) {
	t.Parallel()
	n := newNode("R")
	newCore(t).open(t, "alpha", alphaKey, n)
	<-n.accepted
}

func TestATunnelWithAWrongKeyAnUnknownNameOrAnInvalidNameIsRefusedBeforeItOpens(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := newNode("R")
	for _, opened := range []struct{ name, key string }{
		{"alpha", strings.Repeat("0", 64)},
		{"beta", alphaKey},
		{"Alpha.1", alphaKey},
	} {
		if err := <-c.open(t, opened.name, opened.key, n).ended; status.Code(err) != codes.Unauthenticated {
			t.Errorf("the tunnel of %s ends with %v, want Unauthenticated", opened.name, err)
		}
		if info, err := c.link.Info(t.Context(), opened.name, "0123"); !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("Info of %s returns %+v, %v; want ErrNotConnected", opened.name, info, err)
		}
	}
	if len(n.accepted) != 0 {
		t.Error("a refused tunnel was told it is accepted")
	}
}

func TestARequestIsAnsweredByTheConnectedNode(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := newNode("R")
	c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	info, err := c.link.Info(t.Context(), "alpha", "0123")
	if err != nil || info != (nodes.Info{Name: "alpha", Version: "R"}) {
		t.Errorf("the answer is %+v, %v; want name alpha and version R", info, err)
	}
	if asked := <-n.asked; asked != "0123" {
		t.Errorf("the node is asked with the identifier %q, want 0123", asked)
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
			t.Fatalf("the tunnel ends with %v, want its close by the node", err)
		}
		synctest.Wait()
		if info, err := c.link.Info(t.Context(), "alpha", "0123"); !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("Info of a disconnected node returns %+v, %v; want ErrNotConnected", info, err)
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
		t.Errorf("the first tunnel ends with %v, want its close", err)
	}
	if info, err := c.link.Info(t.Context(), "alpha", "0123"); err != nil || info.Version != "R2" {
		t.Errorf("the answer is %+v, %v; want the second node's", info, err)
	}
}

func TestASwitchRequestIsAnsweredByTheConnectedNode(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := newNode("R")
	c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	if err := c.link.SwitchEngine(t.Context(), "alpha", "0123", "two"); err != nil {
		t.Errorf("the switch returns %v, want nil", err)
	}
	if asked := <-n.asked; asked != "0123 two" {
		t.Errorf("the node is asked %q, want the identifier 0123 and the engine two", asked)
	}
}

func TestASwitchThatFailsOnTheNodeReturnsItsText(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	n := newNode("R")
	n.failure = errors.New("boom")
	c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	var remote *nodes.RemoteError
	if err := c.link.SwitchEngine(t.Context(), "alpha", "0123", "two"); !errors.As(err, &remote) || remote.Cause != "boom" {
		t.Errorf("the switch returns %v, want the remote error boom", err)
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
	go func() { answer <- c.link.SwitchEngine(t.Context(), "alpha", "0123", "two") }()
	<-n.asked
	opened.close()
	var remote *nodes.RemoteError
	if err := <-answer; !errors.As(err, &remote) || remote.Cause != "node disconnected" {
		t.Errorf("the switch returns %v, want the remote error node disconnected", err)
	}
}
