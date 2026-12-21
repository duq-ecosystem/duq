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
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

var alphaKey = strings.Repeat("a1", 32)

// core serves the tunnel service to the node in the test's process: it hands every tunnel it accepts to the test, and
// ends every stream with refusal when that is set.
type core struct {
	listener *bufconn.Listener
	refusal  error
	// opened receives the time of every stream the node opens.
	opened  chan time.Time
	tunnels chan grpctunnel.TunnelChannel
}

// newIdleCore returns a core whose listener nothing serves yet: a dial to it waits.
func newIdleCore(refusal error) *core {
	return &core{
		listener: bufconn.Listen(1 << 20), refusal: refusal, opened: make(chan time.Time, 8),
		tunnels: make(chan grpctunnel.TunnelChannel, 8),
	}
}

func newCore(t *testing.T, refusal error) *core {
	t.Helper()
	c := newIdleCore(refusal)
	c.serve(t)
	return c
}

// serve serves the tunnel service on the core's listener until the test ends.
func (c *core) serve(t *testing.T) {
	t.Helper()
	handler := grpctunnel.NewTunnelServiceHandler(grpctunnel.TunnelServiceHandlerOptions{
		OnReverseTunnelOpen: func(ch grpctunnel.TunnelChannel) { c.tunnels <- ch },
	})
	server := grpc.NewServer(grpc.StreamInterceptor(
		func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
			c.opened <- time.Now()
			if c.refusal != nil {
				return c.refusal
			}
			return h(srv, ss)
		}))
	tunnelpb.RegisterTunnelServiceServer(server, handler.Service())
	served := make(chan error, 1)
	go func() { served <- server.Serve(c.listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
}

// tunnel waits for the next tunnel the core accepts and returns the client of the node's service over it.
func (c *core) tunnel(t *testing.T) (grpctunnel.TunnelChannel, nodev1.NodeServiceClient) {
	t.Helper()
	ch := <-c.tunnels
	return ch, nodev1.NewNodeServiceClient(ch)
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

// start runs the node alpha with switched as its installation and ready as its readiness, connected to c, and stops
// it when the test ends.
func start(t *testing.T, c *core, switched installation, ready *readiness) *running {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///core",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return c.listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	r := &running{out: make(lines, 64), ready: ready, ended: make(chan error, 1)}
	ctx, stop := context.WithCancelCause(metadata.AppendToOutgoingContext(context.Background(),
		nodes.NameHeader, "alpha", nodes.KeyHeader, nodes.KeyScheme+alphaKey))
	service := node.NewService("alpha", "R", slog.New(slog.NewJSONHandler(r.out, nil)), switched, ready, stop)
	go func() { r.ended <- node.Run(ctx, conn, service) }()
	t.Cleanup(func() {
		stop(nil)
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
		t.Fatal(err)
	}
	return fields
}

// accepted tells the node over client that its tunnel is accepted and waits for its ready line.
func (r *running) accepted(t *testing.T, client nodev1.NodeServiceClient) {
	t.Helper()
	if _, err := client.Accepted(t.Context(), &nodev1.AcceptedRequest{}); err != nil {
		t.Fatal(err)
	}
	if line := r.line(t); line["msg"] != "ready" || line["name"] != "alpha" {
		t.Fatalf("line %v, want msg ready and name alpha", line)
	}
}

func TestTheNodeOpensItsTunnelWithItsNameAndKey(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	start(t, c, nil, &readiness{})
	ch, _ := c.tunnel(t)
	md, _ := metadata.FromIncomingContext(ch.Context())
	if name, auth := md.Get(nodes.NameHeader), md.Get(nodes.KeyHeader); len(name) != 1 || name[0] != "alpha" ||
		len(auth) != 1 || auth[0] != nodes.KeyScheme+alphaKey {
		t.Errorf("duq-node-name %q and authorization %q, want alpha and the bearer of the key", name, auth)
	}
}

// TestAnAcceptedNodeSendsItsReadinessOnce runs on the fake clock of the bubble: the node pauses before it opens its
// tunnel again.
func TestAnAcceptedNodeSendsItsReadinessOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newCore(t, nil)
		n := start(t, c, nil, &readiness{})
		first, client := c.tunnel(t)
		n.accepted(t, client)
		first.Close()
		if line := n.line(t); line["msg"] != "disconnected" {
			t.Fatalf("line %v, want msg disconnected", line)
		}
		_, client = c.tunnel(t)
		n.accepted(t, client)
		if sent := n.ready.sent.Load(); sent != 1 {
			t.Errorf("the node sent its readiness %d times, want once", sent)
		}
	})
}

// TestTheNodeConnectsWhenTheCoreAppears runs on the fake clock of the bubble: the node pauses before it opens its
// tunnel again.
func TestTheNodeConnectsWhenTheCoreAppears(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newIdleCore(nil)
		n := start(t, c, nil, &readiness{})
		c.serve(t)
		first, client := c.tunnel(t)
		n.accepted(t, client)
		first.Close()
		n.line(t)
		_, client = c.tunnel(t)
		n.accepted(t, client)
	})
}

func TestTheNodeAnswersAnInformationRequest(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	n := start(t, c, nil, &readiness{})
	_, client := c.tunnel(t)
	n.accepted(t, client)
	info, err := client.Info(t.Context(), &nodev1.InfoRequest{RequestId: "0123"})
	if err != nil || info.GetName() != "alpha" || info.GetVersion() != "R" {
		t.Errorf("the answer is %v, %v; want name alpha and version R", info, err)
	}
	if line := n.line(t); line["msg"] != "info request" || line["request_id"] != "0123" {
		t.Errorf("line %v, want msg info request and request_id 0123", line)
	}
}

func TestTheNodeSwitchesTheEngineItIsAskedFor(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	switched := make(chan string, 1)
	n := start(t, c, func(_ context.Context, engine string) error {
		switched <- engine
		return nil
	}, &readiness{})
	_, client := c.tunnel(t)
	n.accepted(t, client)
	if _, err := client.SwitchEngine(t.Context(), &nodev1.SwitchEngineRequest{RequestId: "0123", Engine: "two"}); err != nil {
		t.Errorf("the switch returns %v, want nil", err)
	}
	if line := n.line(t); line["msg"] != "engine switch request" || line["request_id"] != "0123" || line["engine"] != "two" {
		t.Errorf("line %v, want msg engine switch request, request_id 0123 and engine two", line)
	}
	if engine := <-switched; engine != "two" {
		t.Errorf("the node switched to %q, want two", engine)
	}
}

func TestASwitchThatFailsOnTheNodeAnswersWithItsText(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	n := start(t, c, func(context.Context, string) error { return errors.New("boom") }, &readiness{})
	_, client := c.tunnel(t)
	n.accepted(t, client)
	_, err := client.SwitchEngine(t.Context(), &nodev1.SwitchEngineRequest{RequestId: "0123", Engine: "two"})
	if s := status.Convert(err); s.Code() != codes.Unknown || s.Message() != "boom" {
		t.Errorf("the switch fails with %v, want the status Unknown with the text boom", err)
	}
}

func TestTheNodeStopsWhenTheCoreRefusesItsKey(t *testing.T) {
	t.Parallel()
	n := start(t, newCore(t, status.Error(codes.Unauthenticated, "refused")), nil, &readiness{})
	if err := <-n.ended; !errors.Is(err, node.ErrRefused) {
		t.Errorf("the node stops with %v, want ErrRefused", err)
	}
	n.ended <- nil
}

func TestTheNodeStopsWhenItsReadinessFails(t *testing.T) {
	t.Parallel()
	c := newCore(t, nil)
	failure := errors.New("no socket")
	n := start(t, c, nil, &readiness{failure: failure})
	_, client := c.tunnel(t)
	if _, err := client.Accepted(t.Context(), &nodev1.AcceptedRequest{}); err == nil {
		t.Error("the node accepted its tunnel without its readiness")
	}
	if err := <-n.ended; !errors.Is(err, failure) {
		t.Errorf("the node stops with %v, want the failure of its readiness", err)
	}
	n.ended <- nil
	if len(n.out) != 0 {
		t.Errorf("the node logged %q, want no ready line", <-n.out)
	}
}

// TestTheNodePausesBeforeItOpensItsTunnelAgain runs on the fake clock of the bubble against a core that ends every
// stream at once with an error that is not a refused key: the pause grows from gRPC's first one and stops growing at
// the ceiling of its backoff.
func TestTheNodePausesBeforeItOpensItsTunnelAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newCore(t, status.Error(codes.Internal, "the store failed"))
		start(t, c, nil, &readiness{})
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
				t.Errorf("pause %d is %v, want one above 0 and not above %v", i, pause, ceiling)
			}
		}
		if pauses[1] < cfg.BaseDelay || pauses[len(pauses)-1] < floor {
			t.Errorf("the pauses are %v, want the second not shorter than %v and the last at the ceiling, not shorter "+
				"than %v", pauses, cfg.BaseDelay, floor)
		}
	})
}
