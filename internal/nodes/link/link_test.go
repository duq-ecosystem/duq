package link

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

var alphaKey = strings.Repeat("a1", 32)

// core is the link served as the core serves it, on a store that holds the hash of alphaKey under node/alpha, and the
// stub a node opens its tunnel with.
type core struct {
	link *Link
	stub tunnelpb.TunnelServiceClient
}

// newCore serves the link newLink builds with closed, which logs nowhere.
func newCore(t *testing.T, closed func(grpctunnel.TunnelChannel), opts ...Option) core {
	t.Helper()
	return newCoreLoggingTo(t, closed, slog.New(slog.DiscardHandler), opts...)
}

// newCoreLoggingTo serves the link newLink builds with closed, which logs to log.
func newCoreLoggingTo(t *testing.T, closed func(grpctunnel.TunnelChannel), log *slog.Logger, opts ...Option) core {
	t.Helper()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l := newLink(store, log, closed, opts...)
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
		// A server stopped before its Serve began returns ErrServerStopped from it.
		if err := <-served; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	})
	return core{link: l, stub: tunnelpb.NewTunnelServiceClient(conn)}
}

// node is the service of a node the test serves over its tunnel where the node of internal/node and the peer of the
// contract cannot give the case: it serves no switch, tells its acceptance to the test and answers the information
// request with alpha and version. The node of internal/node is joined to the link in its tests.
type node struct {
	nodev1.UnimplementedNodeServiceServer
	version  string
	accepted chan struct{}
}

func newNode(version string) *node { return &node{version: version, accepted: make(chan struct{}, 1)} }

func (n *node) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	n.accepted <- struct{}{}
	return &nodev1.AcceptedResponse{}, nil
}

func (n *node) Info(context.Context, *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	return &nodev1.InfoResponse{Name: "alpha", Version: n.version}, nil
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

// Pipeline: A tunnel with a wrong key is refused before it opens.
// Pipeline: A tunnel under another key, an unknown name or an invalid name is refused.
func TestATunnelWithAWrongKeyAnUnknownNameOrAnInvalidNameIsRefusedBeforeItOpens(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	n := newNode("R")
	for _, opened := range []struct {
		name, key string
		// asked is the name the link is then asked for: the zero name for a text that is none.
		asked nodes.Name
	}{
		{name: "alpha", key: strings.Repeat("0", 64), asked: nodestest.Name(t, "alpha")},
		{name: "beta", key: alphaKey, asked: nodestest.Name(t, "beta")},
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

// unready is the service of a node that fails the acceptance with failed.
type unready struct {
	nodev1.UnimplementedNodeServiceServer
	failed error
}

func (n unready) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	return nil, n.failed
}

// records is a log handler that sends every record to its channel.
type records chan slog.Record

func (records) Enabled(context.Context, slog.Level) bool { return true }

func (h records) Handle(_ context.Context, r slog.Record) error {
	h <- r
	return nil
}

func (h records) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h records) WithGroup(string) slog.Handler { return h }

// Pipeline: A node that fails the acceptance is logged and its tunnel is closed.
func TestANodeThatFailsTheAcceptanceIsLoggedAndItsTunnelIsClosed(t *testing.T) {
	t.Parallel()
	logged := make(records, 1)
	c := newCoreLoggingTo(t, nil, slog.New(logged))
	opened := c.open(t, "alpha", alphaKey, unready{failed: errors.New("readiness notification: no socket")})
	record := <-logged
	attrs := map[string]string{}
	record.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.String()
		return true
	})
	if record.Level != slog.LevelError || record.Message != "node not accepted" || attrs["node"] != "alpha" ||
		!strings.Contains(attrs["error"], "readiness notification: no socket") || len(attrs) != 2 {
		t.Errorf("the link logged %v %q %v; want an error %q of the node alpha with the node's failure", record.Level, record.Message, attrs, "node not accepted")
	}
	if err := <-opened.ended; err != nil {
		t.Errorf("the tunnel ends with %v; want nil, its close", err)
	}
	if version, err := c.link.Version(t.Context(), nodestest.Name(t, "alpha"), "0123"); !errors.Is(err, nodes.ErrNotConnected) {
		t.Errorf("Version(%q, %q) = %q, %v; want %v", "alpha", "0123", version, err, nodes.ErrNotConnected)
	}
}

// Pipeline: A second tunnel of a name closes the first.
func TestASecondTunnelOfANameClosesTheFirst(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	first, second := newNode("R1"), newNode("R2")
	opened := c.open(t, "alpha", alphaKey, first)
	<-first.accepted
	c.open(t, "alpha", alphaKey, second)
	<-second.accepted
	if err := <-opened.ended; err != nil {
		t.Errorf("the first tunnel ends with %v; want nil, its close", err)
	}
	if version, err := c.link.Version(t.Context(), nodestest.Name(t, "alpha"), "0123"); err != nil || version != "R2" {
		t.Errorf("Version(%q, %q) = %q, %v; want the version %q of the second node, nil", "alpha", "0123", version, err, "R2")
	}
}

// Pipeline: A call the node does not serve is the node's answer, not a disconnect.
func TestACallTheNodeDoesNotServeIsTheNodesAnswerNotADisconnect(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	n := newNode("R")
	c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	err := c.link.Upgrade(t.Context(), nodestest.Name(t, "alpha"), "0123")
	var remote *nodes.RemoteError
	if !errors.As(err, &remote) || !strings.Contains(remote.Cause, "not implemented") || remote.Cause == "node disconnected" {
		t.Errorf("Upgrade(%q, %q) of a node that does not serve it = %v; want a *nodes.RemoteError whose text "+
			"holds %q", "alpha", "0123", err, "not implemented")
	}
	if version, err := c.link.Version(t.Context(), nodestest.Name(t, "alpha"), "0123"); err != nil || version != "R" {
		t.Errorf("Version(%q, %q) after it = %q, %v; want %q, nil", "alpha", "0123", version, err, "R")
	}
}

type halfCloseVoiceServer struct {
	voicev1.UnimplementedVoiceServiceServer
}

func (halfCloseVoiceServer) Stream(stream grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown]) error {
	if _, err := stream.Recv(); err != nil {
		return err
	}
	// Wait for client half-close (io.EOF), then send downstream AudioDown frames.
	for {
		_, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	return stream.Send(&voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: 1, OpusFrame: []byte("drained")})
}

// Pipeline: Upstream EOF drains remaining downstream frames
func TestLinkStreamUpstreamHalfCloseDrainsDownstream(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, halfCloseVoiceServer{})
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-halfclose",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p7Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	l := New(store, slog.New(slog.DiscardHandler), WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///p1-halfclose",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p1Conn.Close(); err != nil {
			t.Error(err)
		}
	})

	ctx := metadata.NewOutgoingContext(t.Context(), metadata.Pairs(
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	))
	stream, err := nodev1.NewNodeVoiceServiceClient(p1Conn).Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&voicev1.AudioUp{Node: "alpha", Epoch: 1, Seq: 0}); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	down, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv() after CloseSend = %v, want drained frame", err)
	}
	if string(down.GetOpusFrame()) != "drained" {
		t.Fatalf("OpusFrame = %q, want drained", down.GetOpusFrame())
	}
}

func TestLinkConnectedTracksReverseTunnels(t *testing.T) {
	t.Parallel()
	closed := make(chan struct{}, 1)
	c := newCore(t, func(grpctunnel.TunnelChannel) {
		select {
		case closed <- struct{}{}:
		default:
		}
	})
	if got := c.link.Connected(); len(got) != 0 {
		t.Fatalf("initial Connected() = %v, want empty", got)
	}
	n := newNode("R1")
	sess := c.open(t, "alpha", alphaKey, n)
	<-n.accepted
	if got := c.link.Connected(); !got["alpha"] || len(got) != 1 {
		t.Fatalf("Connected() while open = %v, want {alpha: true}", got)
	}
	sess.close()
	if err := <-sess.ended; err != nil && !errors.Is(err, context.Canceled) && status.Code(err) != codes.Canceled {
		t.Fatalf("ended = %v", err)
	}
	<-closed
	if got := c.link.Connected(); len(got) != 0 {
		t.Fatalf("Connected() after close = %v, want empty", got)
	}
}
