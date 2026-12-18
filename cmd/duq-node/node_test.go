package main

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/version"
)

const testKey = "abababababababababababababababababababababababababababababababab"

func TestMain(m *testing.M) {
	version.Revision = "R"
	m.Run()
}

func environment(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
}

func validEnvironment() map[string]string {
	return map[string]string{
		"DUQ_NODE_NAME":         "alpha",
		"DUQ_NODE_GATEWAY_ADDR": "gateway:9092",
		"DUQ_NODE_KEY":          testKey,
	}
}

// runWith runs the program with vars as its environment and returns its exit code and standard error.
func runWith(vars map[string]string) (int, string) {
	var stdout, stderr bytes.Buffer
	code := run(nil, environment(vars), &stdout, &stderr)
	return code, stderr.String()
}

func TestNodeNameWithAForbiddenCharacter(t *testing.T) {
	t.Parallel()
	vars := validEnvironment()
	vars["DUQ_NODE_NAME"] = "my.node"
	code, stderr := runWith(vars)
	if code != 1 || !strings.HasPrefix(stderr, "duq-node: ") || !strings.Contains(stderr, "DUQ_NODE_NAME") ||
		strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestNodeVariableAbsent(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"DUQ_NODE_NAME", "DUQ_NODE_GATEWAY_ADDR", "DUQ_NODE_KEY"} {
		vars := validEnvironment()
		delete(vars, name)
		code, stderr := runWith(vars)
		if code != 1 || !strings.HasPrefix(stderr, "duq-node: ") || !strings.Contains(stderr, name) {
			t.Errorf("without %s: exit %d, stderr %q", name, code, stderr)
		}
	}
}

func TestNodeKeyOfAWrongForm(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"abc", strings.Repeat("z", 64), testKey + "ab"} {
		vars := validEnvironment()
		vars["DUQ_NODE_KEY"] = key
		code, stderr := runWith(vars)
		if code != 1 || !strings.Contains(stderr, "DUQ_NODE_KEY") || strings.Contains(stderr, key) {
			t.Errorf("key %q: exit %d, stderr %q", key, code, stderr)
		}
	}
}

// lines is the node's standard output: each write of the logger is one line.
type lines chan string

func (l lines) Write(p []byte) (int, error) {
	l <- string(p)
	return len(p), nil
}

// next returns the next line of the node's output, decoded.
func (l lines) next(t *testing.T) map[string]any {
	t.Helper()
	var line map[string]any
	if err := json.Unmarshal([]byte(<-l), &line); err != nil {
		t.Fatal(err)
	}
	return line
}

func (l lines) expect(t *testing.T, msg string) map[string]any {
	t.Helper()
	line := l.next(t)
	if line["msg"] != msg {
		t.Fatalf("line %v, want msg %q", line, msg)
	}
	return line
}

// session is one stream a node opened to the gateway of the test; the stream ends with the error sent on end.
type session struct {
	stream grpc.BidiStreamingServer[nodev1.ConnectRequest, nodev1.ConnectResponse]
	end    chan error
}

// gateway hands each stream opened to it to the test.
type gateway struct {
	nodev1.UnimplementedLinkServiceServer

	sessions chan session
}

func (g *gateway) Connect(stream grpc.BidiStreamingServer[nodev1.ConnectRequest, nodev1.ConnectResponse]) error {
	s := session{stream: stream, end: make(chan error)}
	g.sessions <- s
	select {
	case err := <-s.end:
		return err
	case <-stream.Context().Done():
		return stream.Context().Err()
	}
}

type fixture struct {
	gateway *gateway
	out     lines
	notices chan struct{}
	exited  chan error
	cancel  context.CancelFunc
	serve   func()
}

// start runs the node alpha against a gateway joined in memory, which starts serving when serve is called. Each
// readiness notification is reported on notices; notify fails when failNotify is set.
func start(t *testing.T, failNotify bool) fixture {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	g := &gateway{sessions: make(chan session)}
	srv := grpc.NewServer()
	nodev1.RegisterLinkServiceServer(srv, g)
	served := make(chan error, 1)
	conn, err := grpc.NewClient("passthrough:///gateway",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	f := fixture{
		gateway: g, out: make(lines, 16), notices: make(chan struct{}, 16), exited: make(chan error, 1), cancel: cancel,
		serve: func() { go func() { served <- srv.Serve(lis) }() },
	}
	n := newNode(f.out, nodev1.NewLinkServiceClient(conn), "alpha", testKey, "R", func() error {
		f.notices <- struct{}{}
		if failNotify {
			return errors.New("no socket")
		}
		return nil
	})
	go func() { f.exited <- n.run(ctx) }()
	t.Cleanup(func() {
		cancel()
		srv.Stop()
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return f
}

// accept waits for the node's next stream, checks its metadata, and welcomes it.
func (f fixture) accept(t *testing.T) session {
	t.Helper()
	s := <-f.gateway.sessions
	md, _ := metadata.FromIncomingContext(s.stream.Context())
	if got := md.Get("duq-node-name"); len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("duq-node-name = %v", got)
	}
	if got := md.Get("authorization"); len(got) != 1 || got[0] != "Bearer "+testKey {
		t.Fatalf("authorization = %v", got)
	}
	welcome := &nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Welcome{Welcome: &nodev1.Welcome{}}}
	if err := s.stream.Send(welcome); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNodeAnswersAnInformationRequest(t *testing.T) {
	t.Parallel()
	f := start(t, false)
	f.serve()
	s := f.accept(t)
	if line := f.out.expect(t, "ready"); line["name"] != "alpha" {
		t.Fatalf("ready line %v", line)
	}
	info := &nodev1.InfoCall{RequestId: "0123", Request: &nodev1.InfoRequest{}}
	if err := s.stream.Send(&nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Info{Info: info}}); err != nil {
		t.Fatal(err)
	}
	if line := f.out.expect(t, "info request"); line["request_id"] != "0123" {
		t.Fatalf("info request line %v", line)
	}
	frame, err := s.stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	result := frame.GetInfoResult()
	if result.GetRequestId() != "0123" || result.GetResponse().GetName() != "alpha" ||
		result.GetResponse().GetVersion() != "R" {
		t.Fatalf("result %v", result)
	}
	f.cancel()
	if err := <-f.exited; err != nil {
		t.Fatalf("the node ended with %v at termination", err)
	}
}

func TestNodeConnectsWhenTheGatewayAppears(t *testing.T) {
	t.Parallel()
	f := start(t, false)
	f.serve()
	first := f.accept(t)
	f.out.expect(t, "ready")
	first.end <- status.Error(codes.Unavailable, "the gateway stops")
	f.out.expect(t, "disconnected")
	f.accept(t)
	f.out.expect(t, "ready")
	if len(f.notices) != 1 {
		t.Fatalf("%d readiness notifications, want 1", len(f.notices))
	}
	select {
	case err := <-f.exited:
		t.Fatalf("the node exited with %v", err)
	default:
	}
}

func TestNodeWaitsForTheGateway(t *testing.T) {
	t.Parallel()
	f := start(t, false)
	select {
	case s := <-f.gateway.sessions:
		t.Fatalf("a stream %v before the gateway serves", s)
	case err := <-f.exited:
		t.Fatalf("the node exited with %v", err)
	case line := <-f.out:
		t.Fatalf("output %q before the gateway serves", line)
	default:
	}
	f.serve()
	f.accept(t)
	f.out.expect(t, "ready")
}

func TestNodeExitsWhenItsKeyIsRefused(t *testing.T) {
	t.Parallel()
	f := start(t, false)
	f.serve()
	s := <-f.gateway.sessions
	s.end <- status.Error(codes.Unauthenticated, "unknown node or wrong key")
	err := <-f.exited
	if err == nil || err.Error() != "the gateway refused the node's key" {
		t.Fatalf("the node ended with %v", err)
	}
}

func TestNodeFailsWhenTheReadinessNotificationFails(t *testing.T) {
	t.Parallel()
	f := start(t, true)
	f.serve()
	f.accept(t)
	if err := <-f.exited; err == nil {
		t.Fatal("the node did not fail")
	}
	select {
	case line := <-f.out:
		t.Fatalf("output %q after a failed notification", line)
	default:
	}
}

func TestNodeNamePatternIsTheBusPattern(t *testing.T) {
	t.Parallel()
	if namePattern != bus.NodeNamePattern {
		t.Fatalf("namePattern %q differs from bus.NodeNamePattern %q", namePattern, bus.NodeNamePattern)
	}
}
