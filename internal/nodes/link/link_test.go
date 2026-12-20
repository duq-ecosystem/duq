package link_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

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
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

var alphaKey = strings.Repeat("a1", 32)

func TestLinkKeepsTheContract(t *testing.T) {
	t.Parallel()
	nodestest.Run(t, func(*testing.T) nodes.Nodes { return link.New(secretstest.NewMemory()) })
}

// core is the link service and a client of it, joined in the test's process.
type core struct {
	link   *link.Link
	client nodev1.LinkServiceClient
}

// newCore serves the link on a store that holds the hash of alphaKey under node/alpha.
func newCore(t *testing.T) core {
	t.Helper()
	store := secretstest.NewMemory()
	sum := sha256.Sum256([]byte(alphaKey))
	if err := store.Put(t.Context(), "node/alpha", hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	l := link.New(store)
	server := grpc.NewServer()
	nodev1.RegisterLinkServiceServer(server, l)
	listener := bufconn.Listen(1 << 20)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	conn, err := grpc.NewClient("passthrough:///link",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return core{link: l, client: nodev1.NewLinkServiceClient(conn)}
}

// connect opens a stream as the node name with key.
func (c core) connect(t *testing.T, name, key string) nodev1.LinkService_ConnectClient {
	t.Helper()
	ctx := metadata.AppendToOutgoingContext(t.Context(), "duq-node-name", name, "authorization", "Bearer "+key)
	stream, err := c.client.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

// welcomed opens a stream as the node alpha with key and waits for its welcome.
func (c core) welcomed(t *testing.T, key string) nodev1.LinkService_ConnectClient {
	t.Helper()
	stream := c.connect(t, "alpha", key)
	frame, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetWelcome() == nil {
		t.Fatalf("the first frame is %v, want welcome", frame)
	}
	return stream
}

// call is a request of the test to the link.
type call struct {
	info nodes.Info
	err  error
}

// ask asks the link for the information of alpha by the request 0123 in a goroutine of its own.
func (c core) ask(t *testing.T) <-chan call {
	t.Helper()
	done := make(chan call, 1)
	go func() {
		info, err := c.link.Info(t.Context(), "alpha", "0123")
		done <- call{info: info, err: err}
	}()
	return done
}

// request receives the next frame of stream, which must be an information request.
func request(t *testing.T, stream nodev1.LinkService_ConnectClient) *nodev1.InfoCall {
	t.Helper()
	frame, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetInfo() == nil {
		t.Fatalf("the frame is %v, want an information request", frame)
	}
	return frame.GetInfo()
}

// reply sends result on stream.
func reply(t *testing.T, stream nodev1.LinkService_ConnectClient, result *nodev1.InfoResult) {
	t.Helper()
	frame := &nodev1.ConnectRequest{Frame: &nodev1.ConnectRequest_InfoResult{InfoResult: result}}
	if err := stream.Send(frame); err != nil {
		t.Fatal(err)
	}
}

func TestARequestIsAnsweredByTheConnectedNode(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.ask(t)
	got := request(t, stream)
	if got.GetRequestId() != "0123" {
		t.Errorf("the node is asked with the identifier %q, want %q", got.GetRequestId(), "0123")
	}
	reply(t, stream, &nodev1.InfoResult{RequestId: got.GetRequestId(), Result: &nodev1.InfoResult_Response{
		Response: &nodev1.InfoResponse{Name: "alpha", Version: "R"},
	}})
	result := <-answer
	if result.err != nil || result.info != (nodes.Info{Name: "alpha", Version: "R"}) {
		t.Errorf("the answer is %+v, %v; want name alpha and version R", result.info, result.err)
	}
}

func TestAStreamWithAWrongKeyAnUnknownNameOrAnInvalidNameIsRefused(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	for _, node := range []struct{ name, key string }{
		{"alpha", strings.Repeat("0", 64)},
		{"beta", alphaKey},
		{"Alpha.1", alphaKey},
	} {
		frame, err := c.connect(t, node.name, node.key).Recv()
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("the stream of %s ends with %v after %v, want Unauthenticated", node.name, err, frame)
		}
	}
	for _, name := range []string{"alpha", "beta", "Alpha.1"} {
		if info, err := c.link.Info(t.Context(), name, "0123"); !errors.Is(err, nodes.ErrNotConnected) {
			t.Errorf("Info of %s returns %+v, %v; want ErrNotConnected", name, info, err)
		}
	}
}

// disconnect closes stream from the node's side and waits until the core has ended it.
func disconnect(t *testing.T, stream nodev1.LinkService_ConnectClient) {
	t.Helper()
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	ended(t, stream)
}

// ended waits until the core has ended stream.
func ended(t *testing.T, stream nodev1.LinkService_ConnectClient) {
	t.Helper()
	if frame, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("the stream gives %v, %v; want its end", frame, err)
	}
}

func TestANodeThatDisconnectedIsNotConnected(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	disconnect(t, c.welcomed(t, alphaKey))
	if info, err := c.link.Info(t.Context(), "alpha", "0123"); !errors.Is(err, nodes.ErrNotConnected) {
		t.Errorf("Info of a disconnected node returns %+v, %v; want ErrNotConnected", info, err)
	}
}

func TestASecondStreamOfANameEndsTheFirst(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	first := c.welcomed(t, alphaKey)
	second := c.welcomed(t, alphaKey)
	ended(t, first)
	answer := c.ask(t)
	got := request(t, second)
	reply(t, second, &nodev1.InfoResult{RequestId: got.GetRequestId(), Result: &nodev1.InfoResult_Response{
		Response: &nodev1.InfoResponse{Name: "alpha", Version: "R"},
	}})
	if result := <-answer; result.err != nil || result.info.Version != "R" {
		t.Errorf("the answer is %+v, %v; want the second stream's", result.info, result.err)
	}
}

func TestARequestWaitingAtADisconnectGetsAnError(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.ask(t)
	request(t, stream)
	disconnect(t, stream)
	result := <-answer
	var remote *nodes.RemoteError
	if !errors.As(result.err, &remote) || remote.Cause != "node disconnected" {
		t.Errorf("the request fails with %v, want the remote error node disconnected", result.err)
	}
}

func TestANodesErrorIsARemoteError(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.ask(t)
	reply(t, stream, &nodev1.InfoResult{RequestId: request(t, stream).GetRequestId(), Result: &nodev1.InfoResult_Error{
		Error: "boom",
	}})
	result := <-answer
	var remote *nodes.RemoteError
	if !errors.As(result.err, &remote) || remote.Cause != "boom" {
		t.Errorf("the request returns %+v, %v; want the remote error boom", result.info, result.err)
	}
}

func TestAnEmptyReplyIsARemoteError(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.ask(t)
	reply(t, stream, &nodev1.InfoResult{RequestId: request(t, stream).GetRequestId()})
	result := <-answer
	var remote *nodes.RemoteError
	if !errors.As(result.err, &remote) || remote.Cause != "empty reply" {
		t.Errorf("the request returns %+v, %v; want the remote error empty reply", result.info, result.err)
	}
}

// switchEngine asks the link to switch the engine of name in a goroutine of its own.
func (c core) switchEngine(t *testing.T, name, requestID, engine string) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- c.link.SwitchEngine(t.Context(), name, requestID, engine) }()
	return done
}

// switchRequest receives the next frame of stream, which must be a switch request.
func switchRequest(t *testing.T, stream nodev1.LinkService_ConnectClient) *nodev1.EngineSwitchCall {
	t.Helper()
	frame, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetEngineSwitch() == nil {
		t.Fatalf("the frame is %v, want a switch request", frame)
	}
	return frame.GetEngineSwitch()
}

// switchReply sends result on stream.
func switchReply(t *testing.T, stream nodev1.LinkService_ConnectClient, result *nodev1.EngineSwitchResult) {
	t.Helper()
	frame := &nodev1.ConnectRequest{Frame: &nodev1.ConnectRequest_EngineSwitchResult{EngineSwitchResult: result}}
	if err := stream.Send(frame); err != nil {
		t.Fatal(err)
	}
}

func TestASwitchRequestIsAnsweredByTheConnectedNode(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.switchEngine(t, "alpha", "0123", "claude")
	got := switchRequest(t, stream)
	if got.GetRequestId() != "0123" || got.GetEngine() != "claude" {
		t.Errorf("the node is asked with the identifier %q and the engine %q, want 0123 and claude",
			got.GetRequestId(), got.GetEngine())
	}
	switchReply(t, stream, &nodev1.EngineSwitchResult{RequestId: got.GetRequestId()})
	if err := <-answer; err != nil {
		t.Errorf("the switch returns %v, want nil", err)
	}
}

func TestASwitchThatFailsOnTheNodeReturnsItsText(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.switchEngine(t, "alpha", "0123", "claude")
	switchReply(t, stream, &nodev1.EngineSwitchResult{RequestId: switchRequest(t, stream).GetRequestId(), Error: "boom"})
	var remote *nodes.RemoteError
	if err := <-answer; !errors.As(err, &remote) || remote.Cause != "boom" {
		t.Errorf("the switch returns %v, want the remote error boom", err)
	}
}

func TestASwitchThatWaitsWhenTheStreamEndsFailsAsDisconnected(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.switchEngine(t, "alpha", "0123", "claude")
	switchRequest(t, stream)
	disconnect(t, stream)
	var remote *nodes.RemoteError
	if err := <-answer; !errors.As(err, &remote) || remote.Cause != "node disconnected" {
		t.Errorf("the switch returns %v, want the remote error node disconnected", err)
	}
}

func TestAResultOfNoWaitingRequestOrOfNoKnownKindEndsTheStream(t *testing.T) {
	t.Parallel()
	for name, frame := range map[string]*nodev1.ConnectRequest{
		"no waiting request": {Frame: &nodev1.ConnectRequest_InfoResult{InfoResult: &nodev1.InfoResult{RequestId: "0123"}}},
		"no known kind":      {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stream := newCore(t).welcomed(t, alphaKey)
			if err := stream.Send(frame); err != nil {
				t.Fatal(err)
			}
			if got, err := stream.Recv(); status.Code(err) != codes.Unknown {
				t.Errorf("the stream gives %v, %v; want its end with an error", got, err)
			}
		})
	}
}

func TestARequestWhoseIdentifierWaitsAlreadyIsRefused(t *testing.T) {
	t.Parallel()
	c := newCore(t)
	stream := c.welcomed(t, alphaKey)
	answer := c.ask(t)
	got := request(t, stream)
	if info, err := c.link.Info(t.Context(), "alpha", "0123"); err == nil {
		t.Errorf("a second request 0123 returns %+v, want an error", info)
	}
	reply(t, stream, &nodev1.InfoResult{RequestId: got.GetRequestId(), Result: &nodev1.InfoResult_Response{
		Response: &nodev1.InfoResponse{Name: "alpha", Version: "R"},
	}})
	if result := <-answer; result.err != nil || result.info.Version != "R" {
		t.Errorf("the first request returns %+v, %v; want the node's answer", result.info, result.err)
	}
}
