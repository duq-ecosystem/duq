package nodes_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	"github.com/duq-ecosystem/duq/internal/gateway/nodes"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

const alphaKey = "abababababababababababababababababababababababababababababababab"

type fixture struct {
	bus    *memoryBus
	client nodev1.LinkServiceClient
}

// serve starts the link service on a store that holds the hash of alphaKey for the node alpha, and returns a client
// joined to it in memory.
func serve(t *testing.T) fixture {
	t.Helper()
	store := newMemoryStore()
	if err := nodes.Keep(t.Context(), store, "alpha", strings.NewReader(alphaKey)); err != nil {
		t.Fatal(err)
	}
	b := newMemoryBus()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	nodev1.RegisterLinkServiceServer(srv, nodes.NewServer(store, b))
	served := make(chan error, 1)
	go func() { served <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	conn, err := grpc.NewClient("passthrough:///gateway",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return fixture{bus: b, client: nodev1.NewLinkServiceClient(conn)}
}

type stream = grpc.BidiStreamingClient[nodev1.ConnectRequest, nodev1.ConnectResponse]

func (f fixture) open(ctx context.Context, t *testing.T, name, key string) stream {
	t.Helper()
	ctx = metadata.AppendToOutgoingContext(ctx, "duq-node-name", name, "authorization", "Bearer "+key)
	s, err := f.client.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// connect opens an accepted stream of alpha and returns it once its welcome has arrived.
func (f fixture) connect(ctx context.Context, t *testing.T) stream {
	t.Helper()
	s := f.open(ctx, t, "alpha", alphaKey)
	frame, err := s.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetWelcome() == nil {
		t.Fatalf("first frame = %v, want welcome", frame)
	}
	return s
}

func (f fixture) expectEvent(t *testing.T, want string) {
	t.Helper()
	if got := <-f.bus.events; got != want {
		t.Fatalf("bus event = %q, want %q", got, want)
	}
}

func (f fixture) expectNoEvent(t *testing.T) {
	t.Helper()
	select {
	case got := <-f.bus.events:
		t.Fatalf("unexpected bus event %q", got)
	default:
	}
}

type reply struct {
	payload []byte
	err     error
}

func (f fixture) requestInfo(requestID string) <-chan reply {
	replies := make(chan reply, 1)
	go func() {
		payload, err := proto.Marshal(&nodev1.InfoRequest{})
		if err == nil {
			payload, err = f.bus.request("duq.node.alpha.info", requestID, payload)
		}
		replies <- reply{payload, err}
	}()
	return replies
}

// answer reads the next frame of s, checks that it is the information request requestID and answers it as the node
// alpha of revision R.
func answer(t *testing.T, s stream, requestID string) {
	t.Helper()
	frame, err := s.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if got := frame.GetInfo().GetRequestId(); got != requestID {
		t.Fatalf("info request_id = %q, want %q", got, requestID)
	}
	result := &nodev1.InfoResult{
		RequestId: requestID,
		Result:    &nodev1.InfoResult_Response{Response: &nodev1.InfoResponse{Name: "alpha", Version: "R"}},
	}
	if err := s.Send(&nodev1.ConnectRequest{Frame: &nodev1.ConnectRequest_InfoResult{InfoResult: result}}); err != nil {
		t.Fatal(err)
	}
}

func expectInfo(t *testing.T, r reply) {
	t.Helper()
	if r.err != nil {
		t.Fatal(r.err)
	}
	var info nodev1.InfoResponse
	if err := proto.Unmarshal(r.payload, &info); err != nil {
		t.Fatal(err)
	}
	if info.GetName() != "alpha" || info.GetVersion() != "R" {
		t.Fatalf("reply = %v, want alpha at R", &info)
	}
}

func TestRefusedStreams(t *testing.T) {
	t.Parallel()
	f := serve(t)
	other := strings.Repeat("0", 64)
	for _, tc := range []struct{ name, key string }{
		{"alpha", other},
		{"beta", alphaKey},
		{"Alpha.1", alphaKey},
	} {
		_, err := f.open(t.Context(), t, tc.name, tc.key).Recv()
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("stream %s: %v, want Unauthenticated", tc.name, err)
		}
	}
	f.expectNoEvent(t)
}

func TestBusRequestIsAnsweredByTheNode(t *testing.T) {
	t.Parallel()
	f := serve(t)
	s := f.connect(t.Context(), t)
	f.expectEvent(t, "subscribe duq.node.alpha.info")
	replies := f.requestInfo("0123")
	answer(t, s, "0123")
	expectInfo(t, <-replies)
}

func TestNameWithoutNodeHasNoResponder(t *testing.T) {
	t.Parallel()
	f := serve(t)
	f.expectNoEvent(t)
	if _, err := f.bus.request("duq.node.alpha.info", "0123", nil); !errors.Is(err, errNoResponders) {
		t.Fatalf("request without a node: %v, want no responders", err)
	}
	s := f.connect(t.Context(), t)
	f.expectEvent(t, "subscribe duq.node.alpha.info")
	if err := s.CloseSend(); err != nil {
		t.Fatal(err)
	}
	f.expectEvent(t, "unsubscribe duq.node.alpha.info")
	f.expectNoEvent(t)
}

func TestSecondStreamEndsTheFirst(t *testing.T) {
	t.Parallel()
	f := serve(t)
	first := f.connect(t.Context(), t)
	f.expectEvent(t, "subscribe duq.node.alpha.info")
	second := f.connect(t.Context(), t)
	if _, err := first.Recv(); err == nil {
		t.Fatal("the first stream did not end")
	}
	f.expectEvent(t, "unsubscribe duq.node.alpha.info")
	f.expectEvent(t, "subscribe duq.node.alpha.info")
	replies := f.requestInfo("0456")
	answer(t, second, "0456")
	expectInfo(t, <-replies)
	f.expectNoEvent(t)
}

func TestRequestWaitingAtDisconnectGetsAnError(t *testing.T) {
	t.Parallel()
	f := serve(t)
	s := f.connect(t.Context(), t)
	f.expectEvent(t, "subscribe duq.node.alpha.info")
	replies := f.requestInfo("0789")
	frame, err := s.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetInfo().GetRequestId() != "0789" {
		t.Fatalf("frame = %v, want the info request 0789", frame)
	}
	if err := s.CloseSend(); err != nil {
		t.Fatal(err)
	}
	r := <-replies
	if r.err == nil || r.err.Error() != "node disconnected" {
		t.Fatalf("reply error = %v, want node disconnected", r.err)
	}
	f.expectEvent(t, "unsubscribe duq.node.alpha.info")
}
