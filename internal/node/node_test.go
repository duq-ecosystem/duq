package node_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

var alphaKey = strings.Repeat("a1", 32)

// core is the core's server in the test's process: opened receives the time of every stream a node opens on it.
type core struct {
	listener atomic.Pointer[bufconn.Listener]
	opened   chan time.Time
	// end ends the server and every stream on it at once, as the end of the core's process does.
	end func()
}

// newIdleCore returns a core whose listener nothing serves yet: a dial to it waits.
func newIdleCore() *core {
	c := &core{opened: make(chan time.Time, 32)}
	c.listener.Store(bufconn.Listen(1 << 20))
	return c
}

// serve serves the tunnel service impl of desc on the core's listener behind interceptor until the test ends.
func (c *core) serve(t *testing.T, interceptor grpc.StreamServerInterceptor, desc *grpc.ServiceDesc, impl any) {
	t.Helper()
	listener := c.listener.Load()
	server := grpc.NewServer(grpc.ChainStreamInterceptor(
		func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
			c.opened <- time.Now()
			return h(srv, ss)
		}, interceptor))
	server.RegisterService(desc, impl)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	c.end = func() {
		c.listener.Store(bufconn.Listen(1 << 20))
		server.Stop()
	}
	t.Cleanup(func() {
		server.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
}

// link serves on c the link of the core, on a store that holds the hash of alphaKey under node/alpha, as the core
// serves it, and returns it.
func (c *core) link(t *testing.T) *link.Link {
	t.Helper()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l := link.New(store, slog.New(slog.DiscardHandler))
	desc, impl := l.Service()
	c.serve(t, l.Authenticate, desc, impl)
	return l
}

// tunnels serves on c, where the link cannot give the case, a tunnel service that hands every tunnel to the test and
// ends every stream with refusal when it is set.
func (c *core) tunnels(t *testing.T, refusal error) chan grpctunnel.TunnelChannel {
	t.Helper()
	tunnels := make(chan grpctunnel.TunnelChannel, 8)
	handler := grpctunnel.NewTunnelServiceHandler(grpctunnel.TunnelServiceHandlerOptions{
		OnReverseTunnelOpen: func(ch grpctunnel.TunnelChannel) { tunnels <- ch },
	})
	c.serve(t, func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
		if refusal != nil {
			return refusal
		}
		return h(srv, ss)
	}, &tunnelpb.TunnelService_ServiceDesc, handler.Service())
	return tunnels
}

// lines receives each line the node logs; the node's logger writes one line per call.
type lines chan string

func (l lines) Write(p []byte) (int, error) {
	l <- string(p)
	return len(p), nil
}

// readiness counts the readiness the node sends, which fails with failure.
type readiness struct {
	sent    atomic.Int32
	failure error
}

func (r *readiness) Ready(context.Context) error {
	r.sent.Add(1)
	return r.failure
}

// running is the node alpha of the revision R, run in a goroutine of the test.
type running struct {
	out   lines
	ready *readiness
	ended chan error
	// stop stops the node.
	stop context.CancelFunc
}

// start runs the node alpha with key, switched as its installation and ready as its readiness, connected to c, and
// stops it when the test ends.
func start(t *testing.T, c *core, key string, switched func(ctx context.Context, engine string) error, ready *readiness) *running {
	t.Helper()
	parsed, err := nodes.ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient("passthrough:///core",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return c.listener.Load().DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	r := &running{out: make(lines, 64), ready: ready, ended: make(chan error, 1), stop: stop}
	alpha := node.Node{
		Name: nodestest.Name(t, "alpha"), Revision: "R", Log: slog.New(slog.NewJSONHandler(r.out, nil)),
		SwitchEngine: switched, TellReady: ready.Ready,
	}
	go func() { r.ended <- node.Run(ctx, conn, alpha, parsed) }()
	t.Cleanup(func() {
		stop()
		if err := <-r.ended; err != nil {
			t.Error(err)
		}
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return r
}

// line waits for the next line the node logs and decodes it.
func (r *running) line(t *testing.T) map[string]any {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(<-r.out), &fields); err != nil {
		t.Fatalf("json.Unmarshal of the node's log line = %v; want nil", err)
	}
	return fields
}

// accepted waits for the line the node logs when the core has accepted its tunnel, and fails when the node stops first.
func (r *running) accepted(t *testing.T) {
	t.Helper()
	select {
	case err := <-r.ended:
		r.ended <- nil
		t.Fatalf("the node stopped with %v before the core accepted its tunnel", err)
	case shown := <-r.out:
		r.out <- shown
	}
	if line := r.line(t); line["msg"] != "ready" || line["name"] != "alpha" {
		t.Fatalf("the node logged %v; want msg ready and name alpha", line)
	}
}

// Pipeline: An information request is answered by the node of the name.
// Pipeline: A node that opens its tunnel with its name and key is reached.
func TestAnInformationRequestIsAnsweredByTheNodeOfTheName(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	l := c.link(t)
	n := start(t, c, alphaKey, nil, &readiness{})
	n.accepted(t)
	if version, err := l.Version(t.Context(), nodestest.Name(t, "alpha"), "0123"); err != nil || version != "R" {
		t.Errorf("Version(%q, %q) = %q, %v; want %q, nil", "alpha", "0123", version, err, "R")
	}
	if line := n.line(t); line["msg"] != "info request" || line["request_id"] != "0123" {
		t.Errorf("the node logged %v; want msg info request and request_id 0123", line)
	}
}

// Pipeline: An accepted tunnel is told to the node.
func TestPipelineAnAcceptedTunnelIsToldToTheNode(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	c.link(t)
	n := start(t, c, alphaKey, nil, &readiness{})
	n.accepted(t)
	if sent := n.ready.sent.Load(); sent != 1 {
		t.Errorf("the node sent its readiness %d times; want once", sent)
	}
}

// TestAnAcceptedNodeSendsItsReadinessOnce runs on the fake clock of the bubble: the node pauses before it opens its
// tunnel again. The tunnel is closed by the core, which the link does only for a second node of the name.
func TestAnAcceptedNodeSendsItsReadinessOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newIdleCore()
		tunnels := c.tunnels(t, nil)
		n := start(t, c, alphaKey, nil, &readiness{})
		for range 2 {
			ch := <-tunnels
			if _, err := nodev1.NewNodeServiceClient(ch).Accepted(t.Context(), &nodev1.AcceptedRequest{}); err != nil {
				t.Fatalf("Accepted = %v; want nil", err)
			}
			n.accepted(t)
			ch.Close()
			if line := n.line(t); line["msg"] != "disconnected" {
				t.Fatalf("the node logged %v; want msg disconnected", line)
			}
		}
		if sent := n.ready.sent.Load(); sent != 1 {
			t.Errorf("the node sent its readiness %d times; want once", sent)
		}
	})
}

// Pipeline: The node connects when the core appears.
// TestTheNodeConnectsWhenTheCoreAppears runs on the fake clock of the bubble: the node pauses before it opens its
// tunnel again.
func TestTheNodeConnectsWhenTheCoreAppears(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newIdleCore()
		n := start(t, c, alphaKey, nil, &readiness{})
		c.link(t)
		n.accepted(t)
		c.end()
		if line := n.line(t); line["msg"] != "disconnected" {
			t.Fatalf("the node logged %v; want msg disconnected", line)
		}
		c.link(t)
		n.accepted(t)
	})
}

// Pipeline: A switch request is answered by the connected node.
func TestTheNodeSwitchesTheEngineItIsAskedFor(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	l := c.link(t)
	switched := make(chan string, 1)
	n := start(t, c, alphaKey, func(_ context.Context, engine string) error {
		switched <- engine
		return nil
	}, &readiness{})
	n.accepted(t)
	if err := l.SwitchEngine(t.Context(), nodestest.Name(t, "alpha"), "0123", "two"); err != nil {
		t.Errorf("SwitchEngine(%q, %q, %q) = %v; want nil", "alpha", "0123", "two", err)
	}
	if line := n.line(t); line["msg"] != "engine switch request" || line["request_id"] != "0123" || line["engine"] != "two" {
		t.Errorf("the node logged %v; want msg engine switch request, request_id 0123 and engine two", line)
	}
	if engine := <-switched; engine != "two" {
		t.Errorf("the node switched to %q; want %q", engine, "two")
	}
}

// Pipeline: A failure of the node's handler is a remote error with its text.
// Pipeline: A switch that fails on the node returns its text.
// Pipeline: A switch that fails is logged by the node.
func TestASwitchThatFailsOnTheNodeIsARemoteErrorWithItsText(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	l := c.link(t)
	n := start(t, c, alphaKey, func(context.Context, string) error { return errors.New("boom") }, &readiness{})
	n.accepted(t)
	var remote *nodes.RemoteError
	if err := l.SwitchEngine(t.Context(), nodestest.Name(t, "alpha"), "0123", "two"); !errors.As(err, &remote) || remote.Cause != "boom" {
		t.Errorf("SwitchEngine(%q, %q, %q) = %v; want a *nodes.RemoteError with the cause %q", "alpha", "0123", "two", err, "boom")
	}
	n.line(t)
	if line := n.line(t); line["msg"] != "engine not switched" || line["request_id"] != "0123" || line["engine"] != "two" || line["error"] != "boom" {
		t.Errorf("the node logged %v; want msg engine not switched, request_id 0123, engine two and error boom", line)
	}
}

// TestPipelineASwitchGoesOnWhenItsTunnelEnds asks over a tunnel the test is handed, where the link would wait for the
// node's answer, and ends the core under the switch, as the switch itself does.
func TestPipelineASwitchGoesOnWhenItsTunnelEnds(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	tunnels := c.tunnels(t, nil)
	started, finish := make(chan context.Context), make(chan struct{})
	n := start(t, c, alphaKey, func(ctx context.Context, _ string) error {
		started <- ctx
		<-finish
		return context.Cause(ctx)
	}, &readiness{})
	ch := <-tunnels
	asked := make(chan error, 1)
	go func() {
		_, err := nodev1.NewNodeServiceClient(ch).SwitchEngine(t.Context(), &nodev1.SwitchEngineRequest{RequestId: "0123", Engine: "two"})
		asked <- err
	}()
	switching := <-started
	if line := n.line(t); line["msg"] != "engine switch request" {
		t.Fatalf("the node logged %v; want msg engine switch request", line)
	}
	c.end()
	if err := <-asked; err == nil {
		t.Error("SwitchEngine of a core that ended = nil; want an error")
	}
	if line := n.line(t); line["msg"] != "disconnected" {
		t.Fatalf("the node logged %v; want msg disconnected", line)
	}
	if err := context.Cause(switching); err != nil {
		t.Errorf("the context of the switch ended with %v when its tunnel ended; want it to live as the node does", err)
	}
	close(finish)
	if line := n.line(t); line["msg"] != "engine switched" || line["request_id"] != "0123" || line["engine"] != "two" {
		t.Errorf("the node logged %v; want msg engine switched, request_id 0123 and engine two", line)
	}
}

func TestPipelineANodeThatStopsEndsItsSwitch(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	l := c.link(t)
	started, ended := make(chan struct{}), make(chan error, 1)
	n := start(t, c, alphaKey, func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		ended <- ctx.Err()
		return ctx.Err()
	}, &readiness{})
	n.accepted(t)
	asked := make(chan error, 1)
	go func() { asked <- l.SwitchEngine(t.Context(), nodestest.Name(t, "alpha"), "0123", "two") }()
	<-started
	n.stop()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("the context of the switch ended with %v when the node stopped; want %v", err, context.Canceled)
	}
	if err := <-asked; err == nil {
		t.Error("SwitchEngine of a node that stopped = nil; want an error")
	}
}

func TestTheNodeStopsWhenTheCoreRefusesItsKey(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	c.link(t)
	n := start(t, c, strings.Repeat("0", nodes.KeyDigits), nil, &readiness{})
	if err := <-n.ended; !errors.Is(err, node.ErrRefused) {
		t.Errorf("Run = %v; want %v", err, node.ErrRefused)
	}
	n.ended <- nil
}

// Pipeline: A node whose readiness fails ends with its error.
func TestTheNodeStopsWhenItsReadinessFails(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	c.link(t)
	n := start(t, c, alphaKey, nil, &readiness{failure: errors.New("no socket")})
	if err := <-n.ended; err == nil || err.Error() != "readiness notification: no socket" {
		t.Errorf("Run = %v; want the error %q", err, "readiness notification: no socket")
	}
	n.ended <- nil
	if opened := len(c.opened); opened != 1 {
		t.Errorf("the node opened %d tunnels; want one", opened)
	}
	if len(n.out) != 0 {
		t.Errorf("the node logged %q; want no ready line", <-n.out)
	}
}

// Pipeline: The node pauses before it connects again.
// Pipeline: The pause of the node stops growing at the ceiling of the backoff.
// TestTheNodePausesBeforeItOpensItsTunnelAgain runs on the fake clock of the bubble against a core that ends every
// stream at once with an error that is not a refused key, which the link gives only on a failure of its store: the
// pause grows from gRPC's first one and stops growing at the ceiling of its backoff.
func TestTheNodePausesBeforeItOpensItsTunnelAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newIdleCore()
		c.tunnels(t, status.Error(codes.Internal, "the store failed"))
		start(t, c, alphaKey, nil, &readiness{})
		cfg := backoff.DefaultConfig
		ceiling := time.Duration(float64(cfg.MaxDelay) * (1 + cfg.Jitter))
		floor := time.Duration(float64(cfg.MaxDelay) * (1 - cfg.Jitter))
		last := <-c.opened
		pauses := make([]time.Duration, 0, 20)
		for range 20 {
			opened := <-c.opened
			pauses = append(pauses, opened.Sub(last))
			last = opened
		}
		for i, pause := range pauses {
			if pause <= 0 || pause > ceiling {
				t.Errorf("pause %d is %v; want one above 0 and not above %v", i, pause, ceiling)
			}
		}
		if pauses[1] < cfg.BaseDelay || pauses[len(pauses)-1] < floor {
			t.Errorf("the pauses are %v; want the second not shorter than %v and the last at the ceiling, not shorter "+
				"than %v", pauses, cfg.BaseDelay, floor)
		}
	})
}
