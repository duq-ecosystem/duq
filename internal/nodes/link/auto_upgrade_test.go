package link

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"runtime"
	"testing"
	"time"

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
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

type autoUpgradeNode struct {
	nodev1.UnimplementedNodeServiceServer
	version  string
	accepted chan struct{}
	upgrades chan *nodev1.UpgradeRequest
	block    chan struct{}
	err      error
}

func (n *autoUpgradeNode) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	n.accepted <- struct{}{}
	return &nodev1.AcceptedResponse{}, nil
}

func (n *autoUpgradeNode) Info(context.Context, *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	return &nodev1.InfoResponse{Name: "alpha", Version: n.version}, nil
}

func (n *autoUpgradeNode) Upgrade(_ context.Context, req *nodev1.UpgradeRequest) (*nodev1.UpgradeResponse, error) {
	n.upgrades <- req
	if n.block != nil {
		<-n.block
	}
	if n.err != nil {
		return nil, n.err
	}
	return &nodev1.UpgradeResponse{Version: req.GetTargetVersion()}, nil
}

func newAutoUpgradeCore(t *testing.T, opts ...Option) (*Link, tunnelpb.TunnelServiceClient) {
	t.Helper()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l := New(store, slog.New(slog.DiscardHandler), opts...)
	server := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	server.RegisterService(l.Service())
	lis := bufconn.Listen(1 << 20)
	served := make(chan error, 1)
	go func() { served <- server.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///auto-upgrade",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		server.Stop()
		if err := <-served; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	})
	return l, tunnelpb.NewTunnelServiceClient(conn)
}

func openAutoNode(t *testing.T, stub tunnelpb.TunnelServiceClient, n nodev1.NodeServiceServer) (<-chan error, context.CancelFunc) {
	t.Helper()
	server := grpctunnel.NewReverseTunnelServer(stub)
	nodev1.RegisterNodeServiceServer(server, n)
	ctx, cancel := context.WithCancel(
		metadata.AppendToOutgoingContext(t.Context(), tunnel.NameHeader, "alpha", tunnel.KeyHeader, tunnel.KeyScheme+alphaKey))
	t.Cleanup(cancel)
	ended := make(chan error, 1)
	go func() {
		_, err := server.Serve(ctx)
		ended <- err
	}()
	return ended, cancel
}

func awaitUpgrade(t *testing.T, ch <-chan *nodev1.UpgradeRequest) *nodev1.UpgradeRequest {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	select {
	case req := <-ch:
		return req
	case <-ctx.Done():
		t.Fatal("timed out waiting for auto-upgrade RPC")
		return nil
	}
}

func awaitFinish(t *testing.T, l *Link, wantAttempts int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		l.upgradeMu.Lock()
		inFlight := l.upgradeInFlight["alpha"]
		attempts := l.autoAttempts["alpha"]
		l.upgradeMu.Unlock()
		if !inFlight && attempts == wantAttempts {
			return
		}
		runtime.Gosched()
	}
	t.Fatalf("timed out waiting for finishAutoUpgrade(wantAttempts=%d)", wantAttempts)
}

func targetBinOpt(rev string) Option {
	return WithNodeTargetBinary(func(string, string) ([]byte, []byte, error) {
		return []byte("bin"), []byte("sig"), nil
	}, rev)
}

func TestAutoUpgradeSucceedsAndCancelsStreams(t *testing.T) {
	t.Parallel()
	l, stub := newAutoUpgradeCore(t, WithAutoUpgrade(), WithNodeBinary(
		func() ([]byte, error) { return []byte("b"), nil },
		func() ([]byte, error) { return []byte("s"), nil },
		"rev-2",
	))

	streamCtx, cancelStream := context.WithCancel(t.Context())
	defer cancelStream()
	untrack := l.trackStream("alpha", cancelStream)
	defer untrack()

	outdated := &autoUpgradeNode{
		version:  "rev-1",
		accepted: make(chan struct{}, 2),
		upgrades: make(chan *nodev1.UpgradeRequest, 2),
	}
	ended, _ := openAutoNode(t, stub, outdated)
	<-outdated.accepted
	req := awaitUpgrade(t, outdated.upgrades)
	if req.GetRequestId() != "auto-rev-2" || req.GetTargetVersion() != "rev-2" {
		t.Fatalf("UpgradeRequest = %+v, want auto-rev-2 / rev-2", req)
	}
	if err := <-ended; err != nil {
		t.Fatalf("tunnel ended with %v, want nil close after auto-upgrade", err)
	}
	<-streamCtx.Done()
	awaitFinish(t, l, 0)
}

func TestAutoUpgradeBoundsRetriesDeduplicatesInFlightAndResets(t *testing.T) {
	t.Parallel()
	l, stub := newAutoUpgradeCore(t, WithAutoUpgrade(), targetBinOpt("rev-2"))

	// Transient failure #1 while blocking in flight deduplicates concurrent accept.
	gate := make(chan struct{})
	inflight := &autoUpgradeNode{
		version:  "rev-1",
		accepted: make(chan struct{}, 2),
		upgrades: make(chan *nodev1.UpgradeRequest, 2),
		block:    gate,
		err:      status.Error(codes.Internal, "attempt-1"),
	}
	_, cancel1 := openAutoNode(t, stub, inflight)
	<-inflight.accepted
	awaitUpgrade(t, inflight.upgrades)
	_, cancel2 := openAutoNode(t, stub, inflight)
	<-inflight.accepted
	if len(inflight.upgrades) != 0 {
		t.Fatalf("expected concurrent upgrade to be skipped while first is in flight")
	}
	close(gate)
	awaitFinish(t, l, 1)
	cancel2()
	cancel1()

	// Matching version resets attempts back to 0 and skips upgrade.
	matching := &autoUpgradeNode{
		version:  "rev-2",
		accepted: make(chan struct{}, 1),
		upgrades: make(chan *nodev1.UpgradeRequest, 2),
	}
	_, cancelMatch := openAutoNode(t, stub, matching)
	<-matching.accepted
	if ver, err := l.Version(t.Context(), nodestest.Name(t, "alpha"), "r0"); err != nil || ver != "rev-2" {
		t.Fatalf("Version = (%q, %v), want rev-2", ver, err)
	}
	if len(matching.upgrades) != 0 {
		t.Fatalf("unexpected upgrade on matching version")
	}
	awaitFinish(t, l, 0)
	cancelMatch()

	// Exhaust maxAutoUpgradeAttempts (2) on transient errors; 3rd connect skips upgrade.
	transient := &autoUpgradeNode{
		version:  "rev-1",
		accepted: make(chan struct{}, 4),
		upgrades: make(chan *nodev1.UpgradeRequest, 4),
		err:      status.Error(codes.Internal, "attempt"),
	}
	for want := 1; want <= maxAutoUpgradeAttempts; want++ {
		_, c := openAutoNode(t, stub, transient)
		<-transient.accepted
		awaitUpgrade(t, transient.upgrades)
		awaitFinish(t, l, want)
		c()
	}
	_, cancelThird := openAutoNode(t, stub, transient)
	<-transient.accepted
	if ver, err := l.Version(t.Context(), nodestest.Name(t, "alpha"), "r1"); err != nil || ver != "rev-1" {
		t.Fatalf("3rd tunnel Version = (%q, %v), want rev-1", ver, err)
	}
	if len(transient.upgrades) != 0 {
		t.Fatalf("expected 3rd attempt skipped after %d failures", maxAutoUpgradeAttempts)
	}
	cancelThird()

	// Manual Upgrade resets the retry counter.
	transient.err = nil
	endedManual, _ := openAutoNode(t, stub, transient)
	<-transient.accepted
	if ver, err := l.Version(t.Context(), nodestest.Name(t, "alpha"), "pre-manual"); err != nil || ver != "rev-1" {
		t.Fatalf("pre-manual Version = (%q, %v), want rev-1", ver, err)
	}
	if err := l.Upgrade(t.Context(), nodestest.Name(t, "alpha"), "manual-1"); err != nil {
		t.Fatalf("manual Upgrade error = %v", err)
	}
	awaitUpgrade(t, transient.upgrades)
	if err := <-endedManual; err != nil {
		t.Fatalf("endedManual = %v, want nil close", err)
	}
	awaitFinish(t, l, 0)
}

func TestAutoUpgradePermanentErrorsAndEdgeGuards(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{name: "not found", err: status.Error(codes.NotFound, "missing"), want: true},
		{name: "unimplemented", err: status.Error(codes.Unimplemented, "no rpc"), want: true},
		{name: "not available", err: errors.New("node binary is not available"), want: true},
		{name: "not signed", err: errors.New(`duq-node of "v2" is not signed by the project's release key`), want: true},
		{name: "not configured", err: errors.New("node upgrade is not configured"), want: true},
		{name: "transient", err: status.Error(codes.Internal, "temporary io"), want: false},
	} {
		if got := isPermanentUpgradeError(tc.err); got != tc.want {
			t.Errorf("isPermanentUpgradeError(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	l, stub := newAutoUpgradeCore(t, WithAutoUpgrade(), targetBinOpt("rev-2"))
	perm := &autoUpgradeNode{
		version:  "rev-1",
		accepted: make(chan struct{}, 3),
		upgrades: make(chan *nodev1.UpgradeRequest, 3),
		err:      status.Error(codes.NotFound, "missing"),
	}
	_, cancel1 := openAutoNode(t, stub, perm)
	<-perm.accepted
	awaitUpgrade(t, perm.upgrades)
	awaitFinish(t, l, maxAutoUpgradeAttempts)
	cancel1()

	_, cancel2 := openAutoNode(t, stub, perm)
	<-perm.accepted
	if ver, err := l.Version(t.Context(), nodestest.Name(t, "alpha"), "r2"); err != nil || ver != "rev-1" {
		t.Fatalf("2nd tunnel Version = (%q, %v), want rev-1", ver, err)
	}
	if len(perm.upgrades) != 0 {
		t.Fatalf("expected permanent error to stop retries after 1st attempt")
	}
	cancel2()

	// Disabled WithAutoUpgrade, missing binary source, empty revision, or empty node version skips auto-upgrade.
	for _, tc := range []struct {
		opts    []Option
		version string
	}{
		{opts: []Option{targetBinOpt("rev-2")}, version: "rev-1"},
		{opts: []Option{WithAutoUpgrade()}, version: "rev-1"},
		{opts: []Option{WithAutoUpgrade(), targetBinOpt("")}, version: "rev-1"},
		{opts: []Option{WithAutoUpgrade(), targetBinOpt("rev-2")}, version: ""},
		{opts: []Option{WithAutoUpgrade(), targetBinOpt("rev-2")}, version: "android-rev-1"},
	} {
		lSkip, stubSkip := newAutoUpgradeCore(t, tc.opts...)
		nSkip := &autoUpgradeNode{
			version:  tc.version,
			accepted: make(chan struct{}, 1),
			upgrades: make(chan *nodev1.UpgradeRequest, 1),
		}
		_, cSkip := openAutoNode(t, stubSkip, nSkip)
		<-nSkip.accepted
		if ver, err := lSkip.Version(t.Context(), nodestest.Name(t, "alpha"), "r3"); err != nil || ver != tc.version {
			t.Fatalf("skip Version = (%q, %v), want %q", ver, err, tc.version)
		}
		if len(nSkip.upgrades) != 0 {
			t.Fatalf("expected no auto-upgrade for opts=%d version=%q", len(tc.opts), tc.version)
		}
		cSkip()
	}

	// Tunnel cancellation during auto-upgrade does not increment retry counter.
	lCancel, stubCancel := newAutoUpgradeCore(t, WithAutoUpgrade(), targetBinOpt("rev-2"))
	nCancel := &autoUpgradeNode{
		version:  "rev-1",
		accepted: make(chan struct{}, 1),
		upgrades: make(chan *nodev1.UpgradeRequest, 1),
		err:      status.Error(codes.Canceled, "tunnel closed"),
	}
	_, cCancel := openAutoNode(t, stubCancel, nCancel)
	<-nCancel.accepted
	awaitUpgrade(t, nCancel.upgrades)
	awaitFinish(t, lCancel, 0)
	cCancel()

	// WithStore without WithAutoUpgrade persists Info without upgrading.
	st := &stubNodeStore{upserted: make(chan nodes.Record, 1)}
	lStore, stubStore := newAutoUpgradeCore(t, WithStore(st), targetBinOpt("rev-2"))
	nStore := &autoUpgradeNode{
		version:  "rev-1",
		accepted: make(chan struct{}, 1),
		upgrades: make(chan *nodev1.UpgradeRequest, 1),
	}
	_, cStore := openAutoNode(t, stubStore, nStore)
	<-nStore.accepted
	rec := <-st.upserted
	if rec.Name.String() != "alpha" || rec.Version != "rev-1" {
		t.Fatalf("upserted = %+v, want alpha rev-1", rec)
	}
	if ver, err := lStore.Version(t.Context(), nodestest.Name(t, "alpha"), "r5"); err != nil || ver != "rev-1" {
		t.Fatalf("store-only Version = (%q, %v), want rev-1", ver, err)
	}
	if len(nStore.upgrades) != 0 {
		t.Fatalf("expected no auto-upgrade when WithAutoUpgrade is not set")
	}
	cStore()
}

type stubNodeStore struct {
	upserted chan nodes.Record
}

func (s *stubNodeStore) Upsert(_ context.Context, r nodes.Record) error {
	s.upserted <- r
	return nil
}

func (*stubNodeStore) SetMeta(context.Context, nodes.Name, string, string, *string) error { return nil }
func (*stubNodeStore) Get(context.Context, nodes.Name) (nodes.Record, error) {
	return nodes.Record{}, nodes.ErrNotConnected
}
func (*stubNodeStore) Touch(context.Context, nodes.Name, time.Time) error { return nil }
func (*stubNodeStore) List(context.Context) ([]nodes.Record, error)       { return nil, nil }
func (*stubNodeStore) Delete(context.Context, nodes.Name) error           { return nil }
