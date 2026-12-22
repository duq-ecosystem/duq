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
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

var alphaKey = strings.Repeat("a1", 32)

// alpha returns the name of the node of the tests.
func alpha(t *testing.T) nodes.Name {
	t.Helper()
	name, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// core is the core's server in the test's process: opened receives the time of every stream a node opens on it.
type core struct {
	listener *bufconn.Listener
	opened   chan time.Time
}

// newIdleCore returns a core whose listener nothing serves yet: a dial to it waits.
func newIdleCore() *core {
	return &core{listener: bufconn.Listen(1 << 20), opened: make(chan time.Time, 32)}
}

// serve serves the tunnel service impl of desc on the core's listener behind interceptor until the test ends.
func (c *core) serve(t *testing.T, interceptor grpc.StreamServerInterceptor, desc *grpc.ServiceDesc, impl any) {
	t.Helper()
	server := grpc.NewServer(grpc.ChainStreamInterceptor(
		func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
			c.opened <- time.Now()
			return h(srv, ss)
		}, interceptor))
	server.RegisterService(desc, impl)
	served := make(chan error, 1)
	go func() { served <- server.Serve(c.listener) }()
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
	l := link.New(store)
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

// installation is the switch of the engine of the node's installation.
type installation func(ctx context.Context, engine string) error

func (i installation) Switch(ctx context.Context, engine string) error { return i(ctx, engine) }

// running is the node alpha of the revision R, run in a goroutine of the test.
type running struct {
	out   lines
	ready *readiness
	ended chan error
}

// start runs the node alpha with key, switched as its installation and ready as its readiness, connected to c, and
// stops it when the test ends.
func start(t *testing.T, c *core, key string, switched installation, ready *readiness) *running {
	t.Helper()
	parsed, err := nodes.ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient("passthrough:///core",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return c.listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	r := &running{out: make(lines, 64), ready: ready, ended: make(chan error, 1)}
	ctx, stop := context.WithCancel(context.Background())
	service := node.NewService(alpha(t), "R", slog.New(slog.NewJSONHandler(r.out, nil)), switched, ready)
	go func() { r.ended <- node.Run(ctx, conn, service, parsed) }()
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

func TestAnInformationRequestIsAnsweredByTheNodeOfTheName(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	l := c.link(t)
	n := start(t, c, alphaKey, nil, &readiness{})
	n.accepted(t)
	if version, err := l.Version(t.Context(), alpha(t), "0123"); err != nil || version != "R" {
		t.Errorf("Version(%q, %q) = %q, %v; want %q, nil", "alpha", "0123", version, err, "R")
	}
	if line := n.line(t); line["msg"] != "info request" || line["request_id"] != "0123" {
		t.Errorf("the node logged %v; want msg info request and request_id 0123", line)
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

// TestTheNodeConnectsWhenTheCoreAppears runs on the fake clock of the bubble: the node pauses before it opens its
// tunnel again.
func TestTheNodeConnectsWhenTheCoreAppears(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newIdleCore()
		n := start(t, c, alphaKey, nil, &readiness{})
		c.link(t)
		n.accepted(t)
	})
}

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
	if err := l.SwitchEngine(t.Context(), alpha(t), "0123", "two"); err != nil {
		t.Errorf("SwitchEngine(%q, %q, %q) = %v; want nil", "alpha", "0123", "two", err)
	}
	if line := n.line(t); line["msg"] != "engine switch request" || line["request_id"] != "0123" || line["engine"] != "two" {
		t.Errorf("the node logged %v; want msg engine switch request, request_id 0123 and engine two", line)
	}
	if engine := <-switched; engine != "two" {
		t.Errorf("the node switched to %q; want %q", engine, "two")
	}
}

func TestASwitchThatFailsOnTheNodeIsARemoteErrorWithItsText(t *testing.T) {
	t.Parallel()
	c := newIdleCore()
	l := c.link(t)
	n := start(t, c, alphaKey, func(context.Context, string) error { return errors.New("boom") }, &readiness{})
	n.accepted(t)
	var remote *nodes.RemoteError
	if err := l.SwitchEngine(t.Context(), alpha(t), "0123", "two"); !errors.As(err, &remote) || remote.Cause != "boom" {
		t.Errorf("SwitchEngine(%q, %q, %q) = %v; want a *nodes.RemoteError with the cause %q", "alpha", "0123", "two", err, "boom")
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
