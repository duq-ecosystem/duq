package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// testCore serves duq.node.v1.LinkService to the node in the test's process and hands each stream the node opens to
// the test.
type testCore struct {
	nodev1.UnimplementedLinkServiceServer

	listener *bufconn.Listener
	streams  chan *testStream
}

// testStream is one stream the node opened; the stream ends with the error the test sends to end.
type testStream struct {
	server nodev1.LinkService_ConnectServer
	end    chan error
}

// newTestCore returns a core that serves on a listener of the test's process until the test ends.
func newTestCore(t *testing.T) *testCore {
	t.Helper()
	c := newIdleCore()
	c.serve(t)
	return c
}

// newIdleCore returns a core whose listener nothing serves yet: a dial to it waits.
func newIdleCore() *testCore {
	return &testCore{listener: bufconn.Listen(1 << 20), streams: make(chan *testStream)}
}

// serve serves the link on the core's listener until the test ends.
func (c *testCore) serve(t *testing.T) {
	t.Helper()
	server := grpc.NewServer()
	nodev1.RegisterLinkServiceServer(server, c)
	served := make(chan error, 1)
	go func() { served <- server.Serve(c.listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
}

func (c *testCore) Connect(server nodev1.LinkService_ConnectServer) error {
	s := &testStream{server: server, end: make(chan error)}
	select {
	case c.streams <- s:
	case <-server.Context().Done():
		return server.Context().Err()
	}
	select {
	case err := <-s.end:
		return err
	case <-server.Context().Done():
		return server.Context().Err()
	}
}

// dial is the dial option that joins the node's connection to the core's listener.
func (c *testCore) dial() grpc.DialOption {
	return grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return c.listener.DialContext(ctx) })
}

// stream waits for the next stream the node opens.
func (c *testCore) stream(t *testing.T) *testStream {
	t.Helper()
	select {
	case s := <-c.streams:
		return s
	case <-t.Context().Done():
		t.Fatal("the node opened no stream")
		return nil
	}
}

// send sends frame to the node.
func (s *testStream) send(t *testing.T, frame *nodev1.ConnectResponse) {
	t.Helper()
	if err := s.server.Send(frame); err != nil {
		t.Fatal(err)
	}
}

// welcome is the frame of an accepted stream.
var welcome = &nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Welcome{Welcome: &nodev1.Welcome{}}}

// lines receives each line the node writes to its standard output; the node's logger writes one line per call.
type lines chan string

func (l lines) Write(p []byte) (int, error) {
	l <- string(p)
	return len(p), nil
}

// runningNode is the node run by the function main calls, in a goroutine of the test.
type runningNode struct {
	out    lines
	stderr *strings.Builder
	stop   context.CancelFunc
	code   chan int
	// exited is set when the test has taken the node's exit code itself.
	exited bool

	mu sync.Mutex
	// asked holds the names of the variables the node looked up.
	asked []string
}

// startNode runs the node with the revision and the environment env, connected to core, and stops it when the test
// ends; a node that stops then exits with 0.
func startNode(t *testing.T, core *testCore, env map[string]string) *runningNode {
	t.Helper()
	return startSwitchingNode(t, core, "R", env, nil)
}

// startSwitchingNode runs the node as startNode does, with switchEngine as its switch of the engine.
func startSwitchingNode(t *testing.T, core *testCore, revision string, env map[string]string,
	switchEngine func(context.Context, string) error,
) *runningNode {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	n := &runningNode{out: make(lines, 1024), stderr: &strings.Builder{}, stop: stop, code: make(chan int, 1)}
	lookup := func(key string) (string, bool) {
		n.mu.Lock()
		n.asked = append(n.asked, key)
		n.mu.Unlock()
		value, ok := env[key]
		return value, ok
	}
	p := program{revision: revision, env: lookup, out: n.out, err: n.stderr, dial: []grpc.DialOption{core.dial()},
		switchEngine: switchEngine}
	go func() { n.code <- run(ctx, p, nil) }()
	t.Cleanup(func() {
		stop()
		if code := <-n.code; !n.exited && code != 0 {
			t.Errorf("the stopped node exited with %d and stderr %q, want 0", code, n.stderr.String())
		}
	})
	return n
}

// line waits for the next line the node writes to its standard output and decodes it.
func (n *runningNode) line(t *testing.T) map[string]any {
	t.Helper()
	select {
	case l := <-n.out:
		var fields map[string]any
		if err := json.Unmarshal([]byte(l), &fields); err != nil {
			t.Fatalf("line %q: %v", l, err)
		}
		return fields
	case code := <-n.code:
		n.code <- code
		t.Fatalf("the node exited with %d and stderr %q", code, n.stderr.String())
		return nil
	}
}

// exit waits for the node to exit by itself and returns its exit code.
func (n *runningNode) exit() int {
	code := <-n.code
	n.code <- code
	n.exited = true
	return code
}

func TestNodeIsReadyOnWelcome(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	node := startNode(t, core, nodeEnvironment("alpha"))
	core.stream(t).send(t, welcome)
	if line := node.line(t); line["msg"] != "ready" || line["name"] != "alpha" {
		t.Errorf("line %v, want msg ready and name alpha", line)
	}
}

func TestNodeConnectsWithItsNameAndKey(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	env := nodeEnvironment("alpha")
	startNode(t, core, env)
	md, _ := metadata.FromIncomingContext(core.stream(t).server.Context())
	if name, auth := md.Get("duq-node-name"), md.Get("authorization"); len(name) != 1 || name[0] != "alpha" ||
		len(auth) != 1 || auth[0] != "Bearer "+env["DUQ_NODE_KEY"] {
		t.Errorf("duq-node-name %q and authorization %q, want alpha and the bearer of DUQ_NODE_KEY", name, auth)
	}
}

func TestNodeAnswersAnInformationRequest(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	node := startNode(t, core, nodeEnvironment("alpha"))
	stream := core.stream(t)
	stream.send(t, welcome)
	node.line(t)
	stream.send(t, &nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Info{Info: &nodev1.InfoCall{
		RequestId: "0123", Request: &nodev1.InfoRequest{},
	}}})
	if line := node.line(t); line["msg"] != "info request" || line["request_id"] != "0123" {
		t.Errorf("line %v, want msg info request and request_id 0123", line)
	}
	frame, err := stream.server.Recv()
	if err != nil {
		t.Fatal(err)
	}
	result := frame.GetInfoResult()
	if response := result.GetResponse(); result.GetRequestId() != "0123" || response.GetName() != "alpha" ||
		response.GetVersion() != "R" {
		t.Errorf("result %v, want request_id 0123, name alpha and version R", result)
	}
}

func TestNodeExitsWhenTheCoreRefusesItsKey(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	node := startNode(t, core, nodeEnvironment("alpha"))
	core.stream(t).end <- status.Error(codes.Unauthenticated, "refused")
	if code, stderr := node.exit(), node.stderr.String(); code != 1 ||
		stderr != "duq-node: the core refused the node's key\n" {
		t.Errorf("exit code %d and stderr %q, want 1 and the refusal of the key", code, stderr)
	}
}

// TestNodeConnectsWhenTheCoreAppears runs on the fake clock of the bubble: the node pauses before it connects again.
func TestNodeConnectsWhenTheCoreAppears(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		core := newIdleCore()
		node := startNode(t, core, nodeEnvironment("alpha"))
		core.serve(t)
		stream := core.stream(t)
		stream.send(t, welcome)
		if line := node.line(t); line["msg"] != "ready" {
			t.Fatalf("line %v, want msg ready", line)
		}
		stream.end <- nil
		if line := node.line(t); line["msg"] != "disconnected" {
			t.Fatalf("line %v, want msg disconnected", line)
		}
		core.stream(t).send(t, welcome)
		if line := node.line(t); line["msg"] != "ready" || line["name"] != "alpha" {
			t.Errorf("line %v, want msg ready and name alpha", line)
		}
	})
}

func TestNodeFailsWhenTheReadinessSocketIsMissing(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	env := nodeEnvironment("alpha")
	env["NOTIFY_SOCKET"] = filepath.Join(t.TempDir(), "missing")
	node := startNode(t, core, env)
	core.stream(t).send(t, welcome)
	if code, stderr := node.exit(), node.stderr.String(); code != 1 || !strings.HasPrefix(stderr, "duq-node: ") {
		t.Errorf("exit code %d and stderr %q, want 1 and an error of duq-node", code, stderr)
	}
	if len(node.out) != 0 {
		t.Errorf("the node wrote %q, want no ready line", <-node.out)
	}
}

func TestNodeReadsNoVariableOfTheBus(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	node := startNode(t, core, nodeEnvironment("alpha"))
	core.stream(t).send(t, welcome)
	node.line(t)
	node.mu.Lock()
	defer node.mu.Unlock()
	for _, name := range node.asked {
		if strings.Contains(name, "NATS") {
			t.Errorf("the node looked up %s", name)
		}
	}
}

// TestNodeConnectsAgainAfterAFrameOfNoKnownKind runs on the fake clock of the bubble: the node ends the stream on a
// frame it does not know and pauses before it connects again.
func TestNodeConnectsAgainAfterAFrameOfNoKnownKind(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		core := newTestCore(t)
		node := startNode(t, core, nodeEnvironment("alpha"))
		core.stream(t).send(t, &nodev1.ConnectResponse{})
		if line := node.line(t); line["msg"] != "disconnected" || line["error"] != "a frame of no known kind" {
			t.Fatalf("line %v, want msg disconnected and the error of the unknown frame", line)
		}
		core.stream(t).send(t, welcome)
		if line := node.line(t); line["msg"] != "ready" {
			t.Errorf("line %v, want msg ready", line)
		}
	})
}

// TestNodePausesBeforeItConnectsAgain runs the node on the fake clock of the bubble against a core that ends every
// stream at once with an error that is not a refused key.
func TestNodePausesBeforeItConnectsAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		core := newTestCore(t)
		startNode(t, core, nodeEnvironment("alpha"))
		opened := make([]time.Time, 0, 3)
		for range 3 {
			stream := core.stream(t)
			opened = append(opened, time.Now())
			stream.end <- status.Error(codes.Internal, "the store failed")
		}
		if first, second := opened[1].Sub(opened[0]), opened[2].Sub(opened[1]); first <= 0 ||
			second < backoff.DefaultConfig.BaseDelay {
			t.Errorf("the node connected again after %v and %v, want a pause each time and the later one not "+
				"shorter than %v", first, second, backoff.DefaultConfig.BaseDelay)
		}
	})
}

// switchCall is the frame of the core's request 0123 to switch the engine to claude.
var switchCall = &nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_EngineSwitch{EngineSwitch: &nodev1.EngineSwitchCall{
	RequestId: "0123", Engine: "claude",
}}}

// switchResult receives the next frame the node sends on stream, which must be a result of a switch.
func switchResult(t *testing.T, stream *testStream) *nodev1.EngineSwitchResult {
	t.Helper()
	frame, err := stream.server.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetEngineSwitchResult() == nil {
		t.Fatalf("the frame is %v, want the result of a switch", frame)
	}
	return frame.GetEngineSwitchResult()
}

func TestNodeAnswersASwitchRequest(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	switched := make(chan string, 1)
	node := startSwitchingNode(t, core, "R", nodeEnvironment("alpha"), func(_ context.Context, engine string) error {
		switched <- engine
		return nil
	})
	stream := core.stream(t)
	stream.send(t, welcome)
	node.line(t)
	stream.send(t, switchCall)
	if line := node.line(t); line["msg"] != "engine switch request" || line["request_id"] != "0123" ||
		line["engine"] != "claude" {
		t.Errorf("line %v, want msg engine switch request, request_id 0123 and engine claude", line)
	}
	if result := switchResult(t, stream); result.GetRequestId() != "0123" || result.GetError() != "" {
		t.Errorf("result %v, want request_id 0123 and no error", result)
	}
	if engine := <-switched; engine != "claude" {
		t.Errorf("the node switched to %q, want claude", engine)
	}
}

func TestNodeAnswersAFailedSwitchWithItsText(t *testing.T) {
	t.Parallel()
	core := newTestCore(t)
	node := startSwitchingNode(t, core, "R", nodeEnvironment("alpha"), func(context.Context, string) error {
		return errors.New("boom")
	})
	stream := core.stream(t)
	stream.send(t, welcome)
	node.line(t)
	stream.send(t, switchCall)
	node.line(t)
	if result := switchResult(t, stream); result.GetRequestId() != "0123" || result.GetError() != "boom" {
		t.Errorf("result %v, want request_id 0123 and the error boom", result)
	}
}
