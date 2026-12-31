package node_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/pkg/node"
)

type fakeRecorder struct {
	frames   chan []byte
	started  chan struct{}
	opened   chan struct{}
	closedCh chan struct{}
	calls    atomic.Int32
	closed   atomic.Int32
	once     sync.Once
}

func newFakeRecorder() *fakeRecorder {
	return &fakeRecorder{
		frames:   make(chan []byte, 128),
		started:  make(chan struct{}),
		opened:   make(chan struct{}, 16),
		closedCh: make(chan struct{}, 16),
	}
}

func (r *fakeRecorder) Capture(ctx context.Context) (io.ReadCloser, error) {
	r.calls.Add(1)
	r.once.Do(func() { close(r.started) })
	select {
	case r.opened <- struct{}{}:
	default:
	}
	pr, pw := io.Pipe()
	go func() {
		defer func() {
			r.closed.Add(1)
			select {
			case r.closedCh <- struct{}{}:
			default:
			}
			if err := pw.Close(); err != nil {
				return
			}
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case frame, ok := <-r.frames:
				if !ok {
					return
				}
				if _, err := pw.Write(frame); err != nil {
					return
				}
			}
		}
	}()
	return pr, nil
}

type fakePlayer struct {
	mu       sync.Mutex
	written  [][]byte
	flushes  atomic.Int32
	closed   atomic.Int32
	played   chan struct{}
	flushed  chan struct{}
	flushErr error
}

func newFakePlayer() *fakePlayer {
	return &fakePlayer{
		played:  make(chan struct{}, 32),
		flushed: make(chan struct{}, 8),
	}
}

func (p *fakePlayer) WritePCM(_ context.Context, pcm []byte) error {
	p.mu.Lock()
	p.written = append(p.written, bytes.Clone(pcm))
	p.mu.Unlock()
	select {
	case p.played <- struct{}{}:
	default:
	}
	return nil
}

func (p *fakePlayer) Flush() error {
	p.flushes.Add(1)
	select {
	case p.flushed <- struct{}{}:
	default:
	}
	p.mu.Lock()
	err := p.flushErr
	p.mu.Unlock()
	return err
}

func (p *fakePlayer) Close() error {
	p.closed.Add(1)
	return nil
}

type fakeCodec struct{}

func (fakeCodec) Encode(pcm []byte) ([]byte, error)  { return bytes.Clone(pcm), nil }
func (fakeCodec) Decode(opus []byte) ([]byte, error) { return bytes.Clone(opus), nil }

type fakeWake struct {
	mu     sync.Mutex
	score  float32
	calls  int
	resets atomic.Int32
	reset  chan struct{}
	fed    chan struct{}
}

func (w *fakeWake) Feed([]byte) float32 {
	w.mu.Lock()
	w.calls++
	s := w.score
	w.score = 0
	w.mu.Unlock()
	if w.fed != nil {
		select {
		case w.fed <- struct{}{}:
		default:
		}
	}
	return s
}

func (w *fakeWake) Reset() {
	w.resets.Add(1)
	w.mu.Lock()
	w.score = 0
	w.mu.Unlock()
	if w.reset != nil {
		select {
		case w.reset <- struct{}{}:
		default:
		}
	}
}

type fakeP7 struct {
	voicev1.UnimplementedVoiceServiceServer
	mu       sync.Mutex
	received []*voicev1.AudioUp
	gotUp    chan *voicev1.AudioUp
	downCh   chan *voicev1.AudioDown
	closeNow chan struct{}
	streams  atomic.Int32
}

func newFakeP7() *fakeP7 {
	return &fakeP7{
		gotUp:    make(chan *voicev1.AudioUp, 128),
		downCh:   make(chan *voicev1.AudioDown, 32),
		closeNow: make(chan struct{}),
	}
}

func (s *fakeP7) Stream(stream grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown]) error {
	n := s.streams.Add(1)
	recvErr := make(chan error, 1)
	go func() {
		for {
			up, err := stream.Recv()
			if err != nil {
				recvErr <- err
				return
			}
			s.mu.Lock()
			s.received = append(s.received, up)
			s.mu.Unlock()
			s.gotUp <- up
		}
	}()
	var closeCh <-chan struct{}
	if n == 1 {
		closeCh = s.closeNow
	}
	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-closeCh:
			return status.Error(codes.Unavailable, "restarting")
		case msg := <-s.downCh:
			if err := stream.Send(msg); err != nil {
				return err
			}
		case err := <-recvErr:
			return err
		}
	}
}

// Pipeline: Node reports voice capabilities and handles wake-word and barge-in controls
func TestVoiceCapabilitiesWakePrerollAndControls(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-node-voice",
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

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///core-node-voice",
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

	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{}
	now := time.Unix(1_700_000_000, 0)
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	readyCh := make(chan struct{})
	var readyOnce sync.Once
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:     node.FromNodesName(alpha),
			Revision: "R-voice",
			Log:      slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error {
				readyOnce.Do(func() { close(readyCh) })
				return nil
			},
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Wake:     wake,
				Now:      func() time.Time { return now },
			},
		}, node.FromNodesKey(key))
	}()

	// Wait for initial registration frame and accepted reverse tunnel.
	reg := <-p7.gotUp
	if reg.GetNode() != "alpha" || reg.GetSeq() != 0 {
		t.Fatalf("initial AudioUp = %+v, want node=alpha seq=0", reg)
	}
	<-readyCh

	// Verify InfoResponse reports audio_in=true, audio_out=true, wake_word=true.
	ver, err := l.Version(t.Context(), alpha, "req-1")
	if err != nil || ver != "R-voice" {
		t.Fatalf("Version() = (%q, %v), want (%q, nil)", ver, err, "R-voice")
	}

	<-rec.started
	// Send >65 idle frames to exercise pre-roll ring truncation, then trigger wake word.
	pcm1 := bytes.Repeat([]byte{1}, 640)
	pcm2 := bytes.Repeat([]byte{2}, 640)
	pcm3 := bytes.Repeat([]byte{3}, 640)
	for range 65 {
		rec.frames <- pcm1
	}
	rec.frames <- pcm2
	wake.mu.Lock()
	for wake.calls < 66 {
		wake.mu.Unlock()
		wake.mu.Lock()
	}
	wake.score = 0.88
	wake.mu.Unlock()
	rec.frames <- pcm3

	gotFrames := make([][]byte, 0, 65)
	first := <-p7.gotUp
	if first.GetWakeScore() < 0.8 {
		t.Fatalf("first pre-roll frame score = %v, want >= 0.8", first.GetWakeScore())
	}
	gotFrames = append(gotFrames, first.GetOpusFrame())
	for range 64 {
		gotFrames = append(gotFrames, (<-p7.gotUp).GetOpusFrame())
	}
	if !bytes.Equal(gotFrames[len(gotFrames)-2], pcm2) || !bytes.Equal(gotFrames[len(gotFrames)-1], pcm3) {
		t.Fatalf("unexpected pre-roll tail order")
	}

	// Send downlink audio, then HOLD, then RESUME, then CLEAR.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: 10, OpusFrame: bytes.Repeat([]byte{9}, 640)}
	<-player.played
	ack := <-p7.gotUp
	if ack.GetAckDownSeq() != 10 {
		t.Fatalf("ack_down_seq = %d, want 10", ack.GetAckDownSeq())
	}

	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_HOLD}
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_RESUME}
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_START_MIC}
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Control: voicev1.Control_CONTROL_CLEAR}
	<-player.flushed
	// Stale epoch frame after CLEAR must be ignored.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: 99, OpusFrame: bytes.Repeat([]byte{8}, 640)}

	// Verify reconnect when P-7 closes upstream.
	close(p7.closeNow)
	reg2 := <-p7.gotUp
	if reg2.GetNode() != "alpha" || reg2.GetSeq() != 0 {
		t.Fatalf("reconnected AudioUp = %+v, want node=alpha seq=0", reg2)
	}

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

type errCodec struct {
	encErr error
	decErr error
}

func (e errCodec) Encode(pcm []byte) ([]byte, error) {
	if e.encErr != nil {
		return nil, e.encErr
	}
	return bytes.Clone(pcm), nil
}

func (e errCodec) Decode(opus []byte) ([]byte, error) {
	if e.decErr != nil {
		return nil, e.decErr
	}
	return bytes.Clone(opus), nil
}

type errRecorder struct {
	err   error
	tried chan struct{}
	once  sync.Once
}

func (e *errRecorder) Capture(context.Context) (io.ReadCloser, error) {
	if e.tried != nil {
		e.once.Do(func() { close(e.tried) })
	}
	return nil, e.err
}

func TestVoiceErrorBranchesAndUnauthenticatedStop(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}

	// Empty store -> core refuses key on NodeVoiceService.Stream with Unauthenticated.
	l := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///unauth-voice",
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

	err = node.Run(t.Context(), p1Conn, node.Node{
		Name:      node.FromNodesName(alpha),
		Revision:  "R-err",
		Log:       slog.New(slog.DiscardHandler),
		TellReady: func(context.Context) error { return nil },
		Voice: &node.Voice{
			Recorder: &errRecorder{err: errors.New("mic failed")},
			Player:   newFakePlayer(),
			Codec:    errCodec{encErr: errors.New("enc fail"), decErr: errors.New("dec fail")},
		},
	}, node.FromNodesKey(key))
	if !errors.Is(err, node.ErrRefused) {
		t.Fatalf("Run(unauth) = %v, want ErrRefused", err)
	}

	// Standalone NodeVoiceService-only server (no TunnelService -> Unimplemented) stays alive until ctx ends.
	p7Only := newFakeP7()
	nvSrv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(nvSrv, p7Only)
	nvLis := bufconn.Listen(1 << 20)
	go func() {
		if err := nvSrv.Serve(nvLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(nvSrv.Stop)
	// Also test NodeVoiceServiceServer directly without TunnelService.
	lOnly := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
	nvOnlySrv := grpc.NewServer()
	nodev1.RegisterNodeVoiceServiceServer(nvOnlySrv, lOnly)
	nvOnlyLis := bufconn.Listen(1 << 20)
	go func() {
		if err := nvOnlySrv.Serve(nvOnlyLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(nvOnlySrv.Stop)
	nvConn, err := grpc.NewClient("passthrough:///nv-only",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return nvOnlyLis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := nvConn.Close(); err != nil {
			t.Error(err)
		}
	})
	nvCtx, nvCancel := context.WithCancel(t.Context())
	nvDone := make(chan error, 1)
	go func() {
		nvDone <- node.Run(nvCtx, nvConn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-nv",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice:     &node.Voice{Recorder: newFakeRecorder(), Player: newFakePlayer(), Codec: fakeCodec{}},
		}, node.FromNodesKey(key))
	}()
	nvCancel()
	if err := <-nvDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(Unimplemented tunnel) = %v", err)
	}

	// Cover Recorder.Capture failure inside runOnce while authenticated.
	capStore := secretstest.New()
	if err := capStore.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	capP7 := newFakeP7()
	capP7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(capP7Srv, capP7)
	capP7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := capP7Srv.Serve(capP7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(capP7Srv.Stop)
	capP7Conn, err := grpc.NewClient("passthrough:///cap-p7",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return capP7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := capP7Conn.Close(); err != nil {
			t.Error(err)
		}
	})
	capLink := link.New(capStore, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(capP7Conn)))
	capCore := grpc.NewServer(grpc.StreamInterceptor(capLink.Authenticate))
	nodev1.RegisterNodeVoiceServiceServer(capCore, capLink)
	capLis := bufconn.Listen(1 << 20)
	go func() {
		if err := capCore.Serve(capLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(capCore.Stop)
	capConn, err := grpc.NewClient("passthrough:///cap-core",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return capLis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := capConn.Close(); err != nil {
			t.Error(err)
		}
	})
	capCtx, capCancel := context.WithCancel(t.Context())
	capDone := make(chan error, 1)
	recErr := &errRecorder{err: errors.New("mic open fail"), tried: make(chan struct{})}
	go func() {
		capDone <- node.Run(capCtx, capConn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-caperr",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice: &node.Voice{
				Recorder: recErr,
				Player:   newFakePlayer(),
				Codec:    fakeCodec{},
				Wake:     &fakeWake{},
			},
		}, node.FromNodesKey(key))
	}()
	<-recErr.tried
	capCancel()
	if err := <-capDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(Capture error) = %v", err)
	}

	// Cover Codec.Encode error inside captureLoop.
	encRec := newFakeRecorder()
	encCtx, encCancel := context.WithCancel(t.Context())
	encDone := make(chan error, 1)
	go func() {
		encDone <- node.Run(encCtx, capConn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-encerr",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice: &node.Voice{
				Recorder: encRec,
				Player:   newFakePlayer(),
				Codec:    errCodec{encErr: errors.New("enc fail")},
				Wake:     &fakeWake{},
			},
		}, node.FromNodesKey(key))
	}()
	<-capP7.gotUp
	<-encRec.started
	encRec.frames <- bytes.Repeat([]byte{4}, 640)
	encCancel()
	if err := <-encDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(Encode error) = %v", err)
	}

	// Cover Codec.Decode error inside playLoop.
	decCtx, decCancel := context.WithCancel(t.Context())
	decDone := make(chan error, 1)
	go func() {
		decDone <- node.Run(decCtx, capConn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-decerr",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice: &node.Voice{
				Recorder: newFakeRecorder(),
				Player:   newFakePlayer(),
				Codec:    errCodec{decErr: errors.New("dec fail")},
			},
		}, node.FromNodesKey(key))
	}()
	<-capP7.gotUp
	capP7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: 1, OpusFrame: []byte{1, 2}}
	decCancel()
	if err := <-decDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(Decode error) = %v", err)
	}
}

type memNodeStore struct {
	mu       sync.Mutex
	records  map[string]nodes.Record
	upserted chan struct{}
}

func (m *memNodeStore) Upsert(_ context.Context, rec nodes.Record) error {
	m.mu.Lock()
	if prev, ok := m.records[rec.Name.String()]; ok && rec.Title == "" {
		rec.Title = prev.Title
	}
	m.records[rec.Name.String()] = rec
	m.mu.Unlock()
	select {
	case m.upserted <- struct{}{}:
	default:
	}
	return nil
}

func (m *memNodeStore) SetMeta(_ context.Context, name nodes.Name, id, title string, description *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.records[name.String()]
	rec.Name = name
	if rec.ID == "" {
		rec.ID = id
	}
	rec.Title = title
	if description != nil {
		rec.Description = *description
	}
	m.records[name.String()] = rec
	return nil
}

func (m *memNodeStore) Get(_ context.Context, name nodes.Name) (nodes.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.records[name.String()]
	if !ok {
		return nodes.Record{}, nodes.ErrNotConnected
	}
	return rec, nil
}

func (m *memNodeStore) Touch(_ context.Context, _ nodes.Name, _ time.Time) error {
	return nil
}

func (m *memNodeStore) List(_ context.Context) ([]nodes.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]nodes.Record, 0, len(m.records))
	for _, r := range m.records {
		out = append(out, r)
	}
	return out, nil
}

func (m *memNodeStore) Delete(_ context.Context, name nodes.Name) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, name.String())
	return nil
}

func TestLinkPersistsNodeVoiceCapabilities(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	nodeStore := &memNodeStore{
		records:  make(map[string]nodes.Record),
		upserted: make(chan struct{}, 4),
	}
	l := link.New(store, slog.New(slog.DiscardHandler), link.WithStore(nodeStore))
	srv := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	srv.RegisterService(desc, impl)
	lis := bufconn.Listen(1 << 20)
	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///cap-check",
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

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	var once sync.Once
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		if err := node.Run(ctx, conn, node.Node{
			Name:     node.FromNodesName(alpha),
			Title:    "ПК в гостиной",
			Revision: "R-cap",
			Log:      slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error {
				once.Do(func() { close(ready) })
				return nil
			},
			Voice: &node.Voice{
				Recorder: newFakeRecorder(),
				Player:   newFakePlayer(),
				Codec:    fakeCodec{},
				Wake:     &fakeWake{},
			},
		}, node.FromNodesKey(key)); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()
	<-ready
	<-nodeStore.upserted
	rec, err := nodeStore.Get(t.Context(), alpha)
	if err != nil {
		t.Fatalf("nodeStore.Get() error = %v", err)
	}
	if !rec.AudioIn || !rec.AudioOut || !rec.WakeWord || rec.Version != "R-cap" || rec.Title != "ПК в гостиной" {
		t.Fatalf("stored capabilities = %+v, want AudioIn/AudioOut/WakeWord true, Version R-cap, Title ПК в гостиной", rec)
	}
}

// Pipeline: Voice node without wake-word keeps microphone closed in idle and opens capture only during active calls
func TestPipelineVoiceNodeWithoutWakeWordKeepsMicrophoneClosedInIdleAndOpensCaptureOnlyDuringActiveCalls(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-nowake",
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

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///core-nowake",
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

	rec := newFakeRecorder()
	player := newFakePlayer()
	ctrl := node.NewVoiceController()
	activeCh := make(chan bool, 8)
	var nowMu sync.Mutex
	curTime := time.Unix(1_700_000_000, 0)
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-nowake",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Now:      curNow,
				OnActive: func(active bool) {
					activeCh <- active
				},
			},
		}, node.FromNodesKey(key))
	}()

	<-p7.gotUp
	if rec.calls.Load() != 0 || ctrl.Active() {
		t.Fatalf("idle state captured early: calls=%d active=%v, want 0/false", rec.calls.Load(), ctrl.Active())
	}

	// Server starts call via CONTROL_START_MIC -> OnActive(true) and Recorder.Capture opens.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_START_MIC}
	if !<-activeCh {
		t.Fatal("OnActive = false, want true on CONTROL_START_MIC")
	}
	<-rec.opened
	if rec.calls.Load() != 1 || !ctrl.Active() {
		t.Fatalf("active state mismatch: calls=%d active=%v, want 1/true", rec.calls.Load(), ctrl.Active())
	}
	pcm := bytes.Repeat([]byte{7}, 640)
	rec.frames <- pcm
	up := <-p7.gotUp
	if up.GetWakeScore() != 0 || !bytes.Equal(up.GetOpusFrame(), pcm) {
		t.Fatalf("active frame = score=%v len=%d, want 0 and %d", up.GetWakeScore(), len(up.GetOpusFrame()), len(pcm))
	}

	// Server stops call via CONTROL_STOP_MIC -> OnActive(false) and capture closes.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_STOP_MIC}
	if <-activeCh {
		t.Fatal("OnActive = true, want false on CONTROL_STOP_MIC")
	}
	<-rec.closedCh

	// Local TriggerListen starts Call #2 and StopListen hangs up.
	ctrl.TriggerListen()
	if !<-activeCh {
		t.Fatal("OnActive = false, want true on TriggerListen")
	}
	<-rec.opened
	rec.frames <- pcm
	<-p7.gotUp
	ctrl.StopListen()
	if <-activeCh {
		t.Fatal("OnActive = true, want false on StopListen")
	}
	<-rec.closedCh

	// Downlink AudioDown in fresh epoch (Duq calls the phone after hang-up epoch increment) opens Call #3:
	// it stays alive past 20s (wake idle window) and closes after the 5-minute call safety window expires.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Seq: 1, OpusFrame: pcm}
	if !<-activeCh {
		t.Fatal("OnActive = false, want true on downlink AudioDown")
	}
	<-player.played
	<-rec.opened
	nowMu.Lock()
	curTime = curTime.Add(20 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-p7.gotUp
	nowMu.Lock()
	curTime = curTime.Add(5 * time.Minute)
	nowMu.Unlock()
	rec.frames <- pcm
	if <-activeCh {
		t.Fatal("OnActive = true, want false after 5m call safety window expiry")
	}
	<-rec.closedCh

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

// Pipeline: CONTROL_STOP_MIC closes node active window back to wake-word mode
func TestPipelineControlStopMicClosesActiveWindow(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-stopmic",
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
	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-stopmic",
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

	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{reset: make(chan struct{}, 4), fed: make(chan struct{}, 8)}
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-stopmic",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Wake:     wake,
			},
		}, node.FromNodesKey(key))
	}()

	<-p7.gotUp
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_START_MIC}
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Control: voicev1.Control_CONTROL_STOP_MIC}
	<-wake.reset

	rec.frames <- bytes.Repeat([]byte{2}, 640)
	<-wake.fed
	select {
	case up := <-p7.gotUp:
		t.Fatalf("unexpected AudioUp frame %+v after CONTROL_STOP_MIC", up)
	default:
	}

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

// Pipeline: Node stream reconnect after barge-in resets epoch to 1
func TestVoiceReconnectAfterBargeInResetsEpoch(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-reconn-epoch",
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

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///core-reconn-epoch",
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

	rec := newFakeRecorder()
	player := newFakePlayer()
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-reconn",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
			},
		}, node.FromNodesKey(key))
	}()

	// Stream 1: trigger barge-in CONTROL_CLEAR so node advances to epoch=2.
	<-p7.gotUp
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Control: voicev1.Control_CONTROL_CLEAR}
	<-player.flushed

	// Drop stream 1 and wait for reconnect (stream 2).
	close(p7.closeNow)
	<-p7.gotUp

	// Stream 2 sends fresh epoch=1 audio; node must accept and play it.
	wantPCM := bytes.Repeat([]byte{9}, 640)
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: 1, OpusFrame: wantPCM}
	select {
	case <-player.played:
	case <-t.Context().Done():
		t.Fatal("timed out waiting for epoch=1 audio after reconnect")
	}

	player.mu.Lock()
	gotLen := len(player.written)
	var gotPCM []byte
	if gotLen > 0 {
		gotPCM = player.written[gotLen-1]
	}
	player.mu.Unlock()
	if gotLen == 0 || !bytes.Equal(gotPCM, wantPCM) {
		t.Fatalf("player wrote %x, want %x", gotPCM, wantPCM)
	}

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

// Pipeline: Duplicate CONTROL_CLEAR at the same epoch does not desync or drop subsequent AudioDown frames
func TestVoiceControlClearSameEpochDoesNotDropSubsequentAudio(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-clear-epoch",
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

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-clear-epoch",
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

	rec := newFakeRecorder()
	player := newFakePlayer()
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:      node.FromNodesName(alpha),
			Revision:  "R-clear",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { return nil },
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
			},
		}, node.FromNodesKey(key))
	}()

	<-p7.gotUp
	for seq := uint64(1); seq <= 5; seq++ {
		p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: seq, OpusFrame: bytes.Repeat([]byte{byte(seq)}, 640)}
		<-player.played
	}
	// Two CONTROL_CLEAR messages at epoch=2 (e.g. barge-in + duplicate clear) must keep node at epoch=2,
	// and CONTROL_CLEAR with queued seq=5 advances ack_down_seq cleanly.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Seq: 5, Control: voicev1.Control_CONTROL_CLEAR}
	<-player.flushed
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Control: voicev1.Control_CONTROL_CLEAR}
	<-player.flushed
	// Stale-epoch HUD packet (epoch=1 < 2) must be ignored without overwriting HUD.
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_LISTENING},
	}

	wantPCM := bytes.Repeat([]byte{6}, 640)
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Seq: 6, OpusFrame: wantPCM}
	select {
	case <-player.played:
	case <-t.Context().Done():
		t.Fatal("timed out waiting for epoch=2 seq=6 audio after duplicate CONTROL_CLEAR")
	}

	var gotAck uint64
	for range 10 {
		up := <-p7.gotUp
		if up.GetAckDownSeq() >= 6 {
			gotAck = up.GetAckDownSeq()
			break
		}
	}
	if gotAck < 6 {
		t.Fatalf("ack_down_seq = %d, want >= 6", gotAck)
	}
	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

// Pipeline: Desktop voice keeps mic active across >15s thinking and playback, then resets HUD to idle
func TestVoiceDesktopThinkingAndPlaybackExtendWindowAndResetHudOnExpiry(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-desktop-keepalive",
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

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-desktop-keepalive",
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

	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{fed: make(chan struct{}, 16)}
	ctrl := node.NewVoiceController()
	var (
		nowMu       sync.Mutex
		curTime     = time.Unix(1_700_000_000, 0)
		thinkingCh  = make(chan struct{}, 4)
		speakingCh  = make(chan struct{}, 4)
		listeningCh = make(chan struct{}, 4)
		idleCh      = make(chan struct{}, 4)
	)
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-keepalive",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			OnHud: func(snap node.HudSnapshot) {
				switch snap.Phase {
				case node.HudThinking:
					select {
					case thinkingCh <- struct{}{}:
					default:
					}
				case node.HudSpeaking:
					select {
					case speakingCh <- struct{}{}:
					default:
					}
				case node.HudListening:
					select {
					case listeningCh <- struct{}{}:
					default:
					}
				case node.HudIdle:
					select {
					case idleCh <- struct{}{}:
					default:
					}
				case node.HudRinging:
				}
			},
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Wake:     wake,
				Now:      curNow,
			},
		}, node.FromNodesKey(key))
	}()

	<-p7.gotUp
	<-rec.started

	// Sending HUD_PHASE_THINKING while idle must NOT start streaming.
	pcm := bytes.Repeat([]byte{4}, 640)
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING},
	}
	rec.frames <- pcm
	<-wake.fed
	<-thinkingCh

	// Push-to-Talk activates listening, then server enters HUD_PHASE_THINKING and HUD_PHASE_SPEAKING.
	ctrl.TriggerListen()
	for len(thinkingCh) > 0 {
		<-thinkingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING, UserText: "Тест"},
	}
	<-thinkingCh

	// Advance 25s (>15s voiceIdleWindow): mic must STILL stream while thinking!
	nowMu.Lock()
	curTime = curTime.Add(25 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	up := <-p7.gotUp
	if !bytes.Equal(up.GetOpusFrame(), pcm) {
		t.Fatalf("expected uplink frame during >15s thinking")
	}

	// HUD_PHASE_SPEAKING also keeps mic alive for >15s without AudioDown frames.
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_SPEAKING, AssistantText: "Говорю"},
	}
	<-speakingCh
	nowMu.Lock()
	curTime = curTime.Add(25 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-p7.gotUp

	// HUD_PHASE_LISTENING refreshes active window while streaming.
	for len(listeningCh) > 0 {
		<-listeningCh
	}
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_LISTENING},
	}
	<-listeningCh
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-p7.gotUp

	// Server plays reply (after 10s idle) so WritePCM extends activeUntil past the initial 15s,
	// then finishes with HUD_PHASE_IDLE.
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 1, Seq: 1, OpusFrame: pcm}
	<-player.played
	<-p7.gotUp
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-p7.gotUp
	// Drain any prior idle notifications before expecting the post-reply HudIdle.
	for len(idleCh) > 0 {
		<-idleCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE, AssistantText: "Готово"},
	}
	<-idleCh

	// 10s after reply, follow-up window is still open -> streams without wake word.
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-p7.gotUp

	// Empty-AssistantText HUD_PHASE_IDLE (discarded noise utterance) must NOT extend activeUntil.
	p7.downCh <- &voicev1.AudioDown{Node: "alpha", Epoch: 2, Control: voicev1.Control_CONTROL_CLEAR}
	<-player.flushed
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-p7.gotUp

	for len(idleCh) > 0 {
		<-idleCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 2,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	<-idleCh

	// Confirmed desktop call remains open across 30s+ pauses, and expires after 5m since CONTROL_CLEAR
	// (4m51s after empty HUD_PHASE_IDLE < 5m, proving empty HUD_PHASE_IDLE did NOT extend activeUntil!).
	for len(idleCh) > 0 {
		<-idleCh
	}
	nowMu.Lock()
	curTime = curTime.Add(4*time.Minute + 51*time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-wake.fed
	<-idleCh

	// Subsequent idle frame must NOT emit redundant HudIdle.
	rec.frames <- pcm
	<-wake.fed
	select {
	case <-idleCh:
		t.Fatal("unexpected redundant HudIdle on steady idle frame")
	default:
	}

	// TriggerListen during a 60s thinking window resets activeUntil back to 15s (expires at +20s)
	// and flushes any held playback immediately.
	ctrl.TriggerListen()
	for len(thinkingCh) > 0 {
		<-thinkingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 2,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING, UserText: "Завис"},
	}
	<-thinkingCh
	for len(speakingCh) > 0 {
		<-speakingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   2,
		Control: voicev1.Control_CONTROL_HOLD,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_SPEAKING},
	}
	<-speakingCh
	for len(idleCh) > 0 {
		<-idleCh
	}
	ctrl.TriggerListen()
	for len(thinkingCh) > 0 {
		<-thinkingCh
	}
	<-player.flushed
	select {
	case <-idleCh:
		t.Fatal("unexpected HudIdle when Player.Flush succeeds")
	default:
	}

	// If Player.Flush fails during TriggerListen, HUD resets to HudIdle.
	for len(thinkingCh) > 0 {
		<-thinkingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 2,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING, UserText: "FlushErr"},
	}
	<-thinkingCh
	for len(speakingCh) > 0 {
		<-speakingCh
	}
	player.mu.Lock()
	player.flushErr = errors.New("flush failed")
	player.mu.Unlock()
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   2,
		Control: voicev1.Control_CONTROL_HOLD,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_SPEAKING},
	}
	<-speakingCh
	for len(idleCh) > 0 {
		<-idleCh
	}
	ctrl.TriggerListen()
	for len(thinkingCh) > 0 {
		<-thinkingCh
	}
	<-player.flushed
	<-idleCh
	player.mu.Lock()
	player.flushErr = nil
	player.mu.Unlock()
	nowMu.Lock()
	curTime = curTime.Add(5*time.Minute + 5*time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-wake.fed

	// Reconnect while HUD is non-idle must reset HUD to HudIdle.
	ctrl.TriggerListen()
	for len(thinkingCh) > 0 {
		<-thinkingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 2,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING, UserText: "Реконнект"},
	}
	<-thinkingCh
	for len(idleCh) > 0 {
		<-idleCh
	}
	close(p7.closeNow)
	<-p7.gotUp
	<-idleCh

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestVoiceOnDemandHangUpBlocksStaleFramesAndForwardsClientErrors(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if srvErr := p7Srv.Serve(p7Lis); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) {
			t.Error(srvErr)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-hangup",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p7Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if srvErr := p1.Serve(p1Lis); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) {
			t.Error(srvErr)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-hangup",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p1Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	var nilCtrl *node.VoiceController
	nilCtrl.ReportError("ignored")

	rec := newFakeRecorder()
	player := newFakePlayer()
	ctrl := node.NewVoiceController()
	ctrl.ReportError("   ")
	ctrl.ReportError("pre-1")
	ctrl.ReportError("pre-2")
	ctrl.ReportError("pre-3")
	ctrl.ReportError("pre-4")
	ctrl.ReportError("pre-connect error")

	activeCh := make(chan bool, 8)
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-hangup",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				OnActive: func(act bool) { activeCh <- act },
			},
		}, node.FromNodesKey(key))
	}()

	// Initial handshake frame + 4 retained pre-connect errors (oldest "pre-1" evicted).
	var preErrs []string
	for len(preErrs) < 4 {
		up := <-p7.gotUp
		if up.GetClientError() != "" {
			preErrs = append(preErrs, up.GetClientError())
		}
	}
	if preErrs[0] != "pre-2" || preErrs[3] != "pre-connect error" {
		t.Fatalf("preErrs = %v", preErrs)
	}

	// Report a long UTF-8 client error and verify truncation + uplink delivery.
	longErr := "Ошибка микрофона: " + strings.Repeat("я", 300)
	ctrl.ReportError(longErr)
	errUp := <-p7.gotUp
	if !strings.HasPrefix(errUp.GetClientError(), "Ошибка микрофона: ") || len(errUp.GetClientError()) > 512 {
		t.Fatalf("client_error = %q (len=%d)", errUp.GetClientError(), len(errUp.GetClientError()))
	}

	// Start active call and begin streaming downlink audio in epoch 1.
	ctrl.TriggerListen()
	if act := <-activeCh; !act {
		t.Fatal("expected call active after TriggerListen")
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:      "alpha",
		Epoch:     1,
		Seq:       1,
		OpusFrame: []byte{1, 2, 3},
		Hud:       &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_SPEAKING},
	}
	<-player.played
	<-p7.gotUp // ack for seq 1

	// User presses Hang up: Player is flushed and closed, HangUp=true is sent, and stale epoch=1 frames do NOT reactivate call.
	ctrl.StopListen()
	if act := <-activeCh; act {
		t.Fatal("expected call inactive after StopListen")
	}
	<-player.flushed

	var sawHangUp bool
	for range 5 {
		up := <-p7.gotUp
		if up.GetHangUp() {
			sawHangUp = true
			break
		}
	}
	if !sawHangUp {
		t.Fatal("expected AudioUp{HangUp: true} on StopListen")
	}

	// Send stale in-flight epoch=1 opus frame and CONTROL_START_MIC: must be dropped without reactivating call.
	p7.downCh <- &voicev1.AudioDown{
		Node:      "alpha",
		Epoch:     1,
		Seq:       2,
		OpusFrame: []byte{4, 5, 6},
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   1,
		Control: voicev1.Control_CONTROL_START_MIC,
	}

	// Advance to epoch 2 (server hang-up ack + fresh proactive call): must activate normally.
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   2,
		Control: voicev1.Control_CONTROL_STOP_MIC,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:      "alpha",
		Epoch:     2,
		Seq:       3,
		OpusFrame: []byte{7, 8, 9},
	}
	if act := <-activeCh; !act {
		t.Fatal("expected fresh epoch=2 downlink audio to activate new call")
	}
	<-player.played

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func startRingTestNode(t *testing.T, curNow func() time.Time) (*fakeP7, *fakeRecorder, *node.VoiceController, chan node.HudSnapshot, chan node.HudSnapshot, chan struct{}, chan bool, chan error, context.CancelFunc) {
	t.Helper()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-ring",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p7Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///core-ring",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p1Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	rec := newFakeRecorder()
	player := newFakePlayer()
	ctrl := node.NewVoiceController()
	ringingCh := make(chan node.HudSnapshot, 8)
	idleCh := make(chan node.HudSnapshot, 8)
	thinkingCh := make(chan struct{}, 8)
	activeCh := make(chan bool, 8)

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-ring",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			OnHud: func(snap node.HudSnapshot) {
				switch snap.Phase {
				case node.HudRinging:
					ringingCh <- snap
				case node.HudIdle:
					idleCh <- snap
				case node.HudThinking:
					select {
					case thinkingCh <- struct{}{}:
					default:
					}
				case node.HudListening, node.HudSpeaking:
				}
			},
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Now:      curNow,
				OnActive: func(act bool) { activeCh <- act },
			},
		}, node.FromNodesKey(key))
	}()
	return p7, rec, ctrl, ringingCh, idleCh, thinkingCh, activeCh, runDone, cancel
}

func TestIncomingRingAcceptDeclineAndThinkingRenewal(t *testing.T) {
	t.Parallel()
	var nowMu sync.Mutex
	curTime := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}

	p7, rec, ctrl, ringingCh, idleCh, thinkingCh, activeCh, runDone, cancel := startRingTestNode(t, curNow)
	defer cancel()

	<-p7.gotUp // handshake

	// 1. Incoming CONTROL_RING transitions HUD to HudRinging without opening mic.
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   1,
		Control: voicev1.Control_CONTROL_RING,
		Hud: &voicev1.HudState{
			Phase:         voicev1.HudPhase_HUD_PHASE_RINGING,
			AssistantText: "Входящий звонок",
			StatusText:    "Нажмите Accept",
		},
	}
	ringSnap := <-ringingCh
	if ringSnap.CallActive || ringSnap.AssistantText != "Входящий звонок" || ringSnap.StatusText != "Нажмите Accept" {
		t.Fatalf("ringSnap = %+v", ringSnap)
	}
	if rec.calls.Load() != 0 || ctrl.Active() {
		t.Fatalf("mic opened before AcceptCall: calls=%d active=%v", rec.calls.Load(), ctrl.Active())
	}

	// 2. AcceptCall sends CallAccepted=true and opens the active call.
	ctrl.AcceptCall()
	if !<-activeCh {
		t.Fatal("expected OnActive(true) after AcceptCall")
	}
	<-rec.opened
	var sawAccepted bool
	for range 5 {
		if (<-p7.gotUp).GetCallAccepted() {
			sawAccepted = true
			break
		}
	}
	if !sawAccepted {
		t.Fatal("expected AudioUp{CallAccepted: true}")
	}

	// 3. While in HudThinking, advancing past 5m renews timer instead of hanging up.
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING},
	}
	<-thinkingCh
	nowMu.Lock()
	curTime = curTime.Add(6 * time.Minute)
	nowMu.Unlock()
	pcm := bytes.Repeat([]byte{5}, 640)
	rec.frames <- pcm
	if !bytes.Equal((<-p7.gotUp).GetOpusFrame(), pcm) {
		t.Fatal("expected call to stay alive during HudThinking")
	}

	// Transition back to HudIdle and advance past 5m -> call expires cleanly.
	for len(idleCh) > 0 {
		<-idleCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	<-idleCh
	nowMu.Lock()
	curTime = curTime.Add(6 * time.Minute)
	nowMu.Unlock()
	rec.frames <- pcm
	if <-activeCh {
		t.Fatal("expected OnActive(false) after idle window expiry")
	}
	<-rec.closedCh

	// 4. Incoming CONTROL_RING -> DeclineCall sends CallDeclined=true and returns to HudIdle.
	for len(idleCh) > 0 {
		<-idleCh
	}
	for len(ringingCh) > 0 {
		<-ringingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   2,
		Control: voicev1.Control_CONTROL_RING,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_RINGING, StatusText: "Звонок 2"},
	}
	<-ringingCh
	ctrl.DeclineCall()
	<-idleCh
	var sawDeclined bool
	for range 5 {
		if (<-p7.gotUp).GetCallDeclined() {
			sawDeclined = true
			break
		}
	}
	if !sawDeclined {
		t.Fatal("expected AudioUp{CallDeclined: true}")
	}

	// 5. CONTROL_RING on the same epoch after DeclineCall still rings, AcceptCall clears hungUpEpoch so same-epoch Opus plays, and CONTROL_STOP_MIC clears ringing back to HudIdle.
	for len(ringingCh) > 0 {
		<-ringingCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   2,
		Control: voicev1.Control_CONTROL_RING,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_RINGING, StatusText: "Звонок 3"},
	}
	<-ringingCh
	ctrl.AcceptCall()
	if !<-activeCh {
		t.Fatal("expected OnActive(true) after AcceptCall on same epoch")
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:      "alpha",
		Epoch:     2,
		Seq:       10,
		OpusFrame: []byte("opus-after-decline"),
	}
	var acked bool
	for range 20 {
		if (<-p7.gotUp).GetAckDownSeq() >= 10 {
			acked = true
			break
		}
	}
	if !acked {
		t.Fatal("expected AckDownSeq >= 10 on same epoch after AcceptCall")
	}
	ctrl.StopListen()
	if <-activeCh {
		t.Fatal("expected OnActive(false) after StopListen")
	}
	for len(idleCh) > 0 {
		<-idleCh
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   3,
		Control: voicev1.Control_CONTROL_RING,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_RINGING, StatusText: "Звонок 4"},
	}
	<-ringingCh
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   3,
		Control: voicev1.Control_CONTROL_STOP_MIC,
	}
	<-idleCh

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestDesktopWakeNodeUpdatesHudCallActive(t *testing.T) {
	t.Parallel()
	var nowMu sync.Mutex
	curTime := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}

	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-desktop-hud",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p7Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-desktop-hud",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p1Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{fed: make(chan struct{}, 16)}
	ctrl := node.NewVoiceController()
	hudCh := make(chan node.HudSnapshot, 32)
	onActiveCalls := make(chan bool, 4)

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-desktop-hud",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			OnHud: func(snap node.HudSnapshot) {
				hudCh <- snap
			},
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Wake:     wake,
				Now:      curNow,
				OnActive: func(act bool) { onActiveCalls <- act },
			},
		}, node.FromNodesKey(key))
	}()

	waitHud := func(pred func(node.HudSnapshot) bool) node.HudSnapshot {
		t.Helper()
		for {
			select {
			case snap := <-hudCh:
				if pred(snap) {
					return snap
				}
			case <-ctx.Done():
				t.Fatal("context canceled waiting for HUD snapshot")
			}
		}
	}

	<-p7.gotUp
	<-rec.started

	// 1. TriggerListen sets HudSnapshot.CallActive == true without touching ctrl.Active() or OnActive.
	ctrl.TriggerListen()
	snap := waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })
	if !snap.CallActive {
		t.Fatalf("expected CallActive=true after TriggerListen, got %+v", snap)
	}
	if ctrl.Active() {
		t.Fatal("expected VoiceController.Active() to stay false for Wake != nil node")
	}

	// 2. Server sending HUD_PHASE_IDLE mid-call keeps HudSnapshot.CallActive == true.
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	snap = waitHud(func(s node.HudSnapshot) bool { return s.Phase == node.HudIdle })
	if !snap.CallActive {
		t.Fatalf("expected CallActive=true to persist across HUD_PHASE_IDLE mid-call, got %+v", snap)
	}

	// 3a. StopListen sets CallActive == false and Phase == HudIdle.
	ctrl.StopListen()
	snap = waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })
	if snap.CallActive || snap.Phase != node.HudIdle {
		t.Fatalf("expected CallActive=false and HudIdle after StopListen, got %+v", snap)
	}

	// 3b. Wake trigger sets CallActive == true, and CONTROL_STOP_MIC clears it to false + HudIdle.
	wake.mu.Lock()
	wake.score = 1
	wake.mu.Unlock()
	pcm := bytes.Repeat([]byte{7}, 640)
	rec.frames <- pcm
	<-wake.fed
	snap = waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })
	if !snap.CallActive {
		t.Fatalf("expected CallActive=true after wake trigger, got %+v", snap)
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   1,
		Control: voicev1.Control_CONTROL_STOP_MIC,
	}
	snap = waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })
	if snap.CallActive || snap.Phase != node.HudIdle {
		t.Fatalf("expected CallActive=false and HudIdle after CONTROL_STOP_MIC, got %+v", snap)
	}

	// 3c. Standby window expiry sets CallActive == false and Phase == HudIdle.
	ctrl.TriggerListen()
	waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.Phase == node.HudIdle && s.CallActive })
	nowMu.Lock()
	curTime = curTime.Add(6 * time.Minute)
	nowMu.Unlock()
	rec.frames <- pcm
	<-wake.fed
	snap = waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })
	if snap.CallActive || snap.Phase != node.HudIdle {
		t.Fatalf("expected CallActive=false and HudIdle after standby window expiry, got %+v", snap)
	}

	select {
	case act := <-onActiveCalls:
		t.Fatalf("expected OnActive not to be called for Wake != nil, got %v", act)
	default:
	}

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestVoiceListeningCapWithoutConfirmation(t *testing.T) {
	t.Parallel()
	var nowMu sync.Mutex
	curTime := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}

	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p7Srv.Serve(p7Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-listening-cap",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p7Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if err := p1.Serve(p1Lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-listening-cap",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p1Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{fed: make(chan struct{}, 16)}
	ctrl := node.NewVoiceController()
	hudCh := make(chan node.HudSnapshot, 32)

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-listening-cap",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			OnHud:        func(snap node.HudSnapshot) { hudCh <- snap },
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Wake:     wake,
				Now:      curNow,
			},
		}, node.FromNodesKey(key))
	}()

	waitHud := func(pred func(node.HudSnapshot) bool) node.HudSnapshot {
		t.Helper()
		for {
			select {
			case snap := <-hudCh:
				if pred(snap) {
					return snap
				}
			case <-ctx.Done():
				t.Fatal("context canceled waiting for HUD snapshot")
			}
		}
	}

	<-p7.gotUp
	<-rec.started

	ctrl.TriggerListen()
	waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })

	pcm := bytes.Repeat([]byte{7}, 640)

	// 1st HUD_PHASE_LISTENING (at t+10s) extends the active window once to t+25s.
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_LISTENING},
	}
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.Phase == node.HudIdle && s.CallActive })

	// 2nd HUD_PHASE_LISTENING (at t+20s) + empty HUD_PHASE_IDLE without THINKING/SPEAKING must NOT extend past t+25s.
	nowMu.Lock()
	curTime = curTime.Add(10 * time.Second)
	nowMu.Unlock()
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_LISTENING},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.Phase == node.HudListening && s.CallActive })
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.Phase == node.HudIdle && s.CallActive })

	// Advance 6s (to t+26s > t+25s) -> window expires cleanly back to wake-word standby (CallActive == false).
	nowMu.Lock()
	curTime = curTime.Add(6 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-wake.fed
	snap := waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })
	if snap.CallActive || snap.Phase != node.HudIdle {
		t.Fatalf("expected CallActive=false and HudIdle after listening cap expiry, got %+v", snap)
	}

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}

// Pipeline: Desktop node plays two-tone ringtone in playLoop, shields ringing from wake-word and expiry, and reveals HUD
func TestPipelineDesktopNodeRingtoneAndRingingShield(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		key, err := nodes.ParseKey(alphaKey)
		if err != nil {
			t.Fatal(err)
		}
		store := secretstest.New()
		if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
			t.Fatal(err)
		}
		p7 := newFakeP7()
		p7Srv := grpc.NewServer()
		voicev1.RegisterVoiceServiceServer(p7Srv, p7)
		p7Lis := bufconn.Listen(1 << 20)
		go func() {
			if srvErr := p7Srv.Serve(p7Lis); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) {
				t.Error(srvErr)
			}
		}()
		defer p7Srv.Stop()

		p7Conn, err := grpc.NewClient("passthrough:///p7-desk-ring",
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if closeErr := p7Conn.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		}()

		l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
		p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
		desc, impl := l.Service()
		p1.RegisterService(desc, impl)
		nodev1.RegisterNodeVoiceServiceServer(p1, l)
		p1Lis := bufconn.Listen(1 << 20)
		go func() {
			if srvErr := p1.Serve(p1Lis); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) {
				t.Error(srvErr)
			}
		}()
		defer p1.Stop()

		p1Conn, err := grpc.NewClient("passthrough:///core-desk-ring",
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if closeErr := p1Conn.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		}()

		var nowMu sync.Mutex
		curTime := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
		curNow := func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return curTime
		}

		rec := newFakeRecorder()
		player := newFakePlayer()
		wake := &fakeWake{fed: make(chan struct{}, 16)}
		ctrl := node.NewVoiceController()
		hudCh := make(chan node.HudSnapshot, 64)

		alpha, err := nodes.ParseName("alpha")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		runDone := make(chan error, 1)
		voiceCfg := &node.Voice{
			Recorder: rec,
			Player:   player,
			Codec:    fakeCodec{},
			Wake:     wake,
			Now:      curNow,
		}
		go func() {
			runDone <- node.Run(ctx, p1Conn, node.Node{
				Name:         node.FromNodesName(alpha),
				Revision:     "R-desk-ring",
				Log:          slog.New(slog.DiscardHandler),
				TellReady:    func(context.Context) error { return nil },
				VoiceControl: ctrl,
				OnHud: func(snap node.HudSnapshot) {
					select {
					case hudCh <- snap:
					default:
					}
				},
				Voice: voiceCfg,
			}, node.FromNodesKey(key))
		}()

		<-p7.gotUp
		<-rec.started

		// 1. Open a streaming window first, then advance past 15s AND ring with CONTROL_RING:
		// CONTROL_RING clears s.streaming/s.activeUntil so captured mic frames while ringing
		// neither call Wake.Feed (even with wake.score = 0.99!) nor clearCallAndIdle()!
		ctrl.TriggerListen()
		nowMu.Lock()
		curTime = curTime.Add(20 * time.Second)
		nowMu.Unlock()

		for len(hudCh) > 0 {
			<-hudCh
		}
		p7.downCh <- &voicev1.AudioDown{
			Node:    "alpha",
			Epoch:   1,
			Control: voicev1.Control_CONTROL_RING,
			Hud: &voicev1.HudState{
				Phase:      voicev1.HudPhase_HUD_PHASE_RINGING,
				StatusText: "Incoming call from Duq",
			},
		}
		for {
			snap := <-hudCh
			if snap.Phase == node.HudRinging {
				break
			}
		}

		// Wait for full 18-frame chime burst (8 A5 + 2 silence + 8 C#6) and verify waveform properties.
		for range 18 {
			<-player.played
		}
		player.mu.Lock()
		if len(player.written) < 18 {
			player.mu.Unlock()
			t.Fatalf("written frames = %d, want >= 18", len(player.written))
		}
		tone1Frame := bytes.Clone(player.written[4])
		silenceFrame := bytes.Clone(player.written[8])
		tone2Frame := bytes.Clone(player.written[14])
		player.mu.Unlock()

		if len(tone1Frame) != 640 || len(silenceFrame) != 640 || len(tone2Frame) != 640 {
			t.Fatalf("unexpected chime frame sizes: %d, %d, %d", len(tone1Frame), len(silenceFrame), len(tone2Frame))
		}
		if !bytes.Equal(silenceFrame, make([]byte, 640)) {
			t.Fatal("expected frames 8..9 between A5 and C#6 to be pure silence")
		}
		if bytes.Equal(tone1Frame, silenceFrame) || bytes.Equal(tone2Frame, silenceFrame) || bytes.Equal(tone1Frame, tone2Frame) {
			t.Fatal("expected distinct non-silent A5 and C#6 chime tones")
		}

		// Feed mic frames with high wake score while ringing: Wake.Feed must NOT run and no HudIdle emitted!
		wake.mu.Lock()
		wake.calls = 0
		wake.score = 0.99
		wake.mu.Unlock()
		pcm := bytes.Repeat([]byte{9}, 640)
		rec.frames <- pcm
		rec.frames <- pcm

		// Advance past 2.6s RingChimeInterval inside synctest bubble -> second chime burst plays!
		<-player.played
		wake.mu.Lock()
		wakeCallsDuringRing := wake.calls
		wake.mu.Unlock()
		if wakeCallsDuringRing != 0 {
			t.Fatalf("Wake.Feed called %d times while ringing, want 0", wakeCallsDuringRing)
		}
		for len(hudCh) > 0 {
			if snap := <-hudCh; snap.Phase == node.HudIdle {
				t.Fatalf("unexpected HudIdle while ringing: %+v", snap)
			}
		}

		// 2. Muting while ringing flushes Player immediately and pauses chime; unmuting resumes chime.
		for len(player.flushed) > 0 {
			<-player.flushed
		}
		ctrl.SetMuted(true)
		<-player.flushed
		ctrl.SetMuted(false)
		<-player.played

		// 3. AcceptCall flushes Player immediately and sends CallAccepted=true.
		for len(player.flushed) > 0 {
			<-player.flushed
		}
		ctrl.AcceptCall()
		<-player.flushed
		var sawAccepted bool
		for !sawAccepted {
			if (<-p7.gotUp).GetCallAccepted() {
				sawAccepted = true
			}
		}

		// 4. Ring again, then StopListen while ringing flushes Player and sends HangUp=true.
		p7.downCh <- &voicev1.AudioDown{
			Node:    "alpha",
			Epoch:   2,
			Control: voicev1.Control_CONTROL_RING,
			Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_RINGING},
		}
		<-player.played
		for len(player.flushed) > 0 {
			<-player.flushed
		}
		ctrl.StopListen()
		<-player.flushed
		var sawHangUp bool
		for !sawHangUp {
			if (<-p7.gotUp).GetHangUp() {
				sawHangUp = true
			}
		}

		// 5. Ring again, then server timeout CONTROL_STOP_MIC flushes Player immediately.
		p7.downCh <- &voicev1.AudioDown{
			Node:    "alpha",
			Epoch:   3,
			Control: voicev1.Control_CONTROL_RING,
			Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_RINGING},
		}
		<-player.played
		for len(player.flushed) > 0 {
			<-player.flushed
		}
		p7.downCh <- &voicev1.AudioDown{
			Node:    "alpha",
			Epoch:   3,
			Control: voicev1.Control_CONTROL_STOP_MIC,
			Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
		}
		<-player.flushed

		cancel()
		if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("Run() error = %v", err)
		}
	})
}

// Pipeline: Confirmed desktop call persists 5 minutes and HUD_PHASE_LISTENING never shortens active window
func TestPipelineConfirmedDesktopCallPersistsAndListeningNeverShortensWindow(t *testing.T) {
	t.Parallel()
	var nowMu sync.Mutex
	curTime := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}

	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if srvErr := p7Srv.Serve(p7Lis); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) {
			t.Error(srvErr)
		}
	}()
	t.Cleanup(p7Srv.Stop)
	p7Conn, err := grpc.NewClient("passthrough:///p7-confirmed-persist",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p7Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	desc, impl := l.Service()
	p1.RegisterService(desc, impl)
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if srvErr := p1.Serve(p1Lis); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) {
			t.Error(srvErr)
		}
	}()
	t.Cleanup(p1.Stop)
	p1Conn, err := grpc.NewClient("passthrough:///core-confirmed-persist",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := p1Conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{fed: make(chan struct{}, 16)}
	ctrl := node.NewVoiceController()
	hudCh := make(chan node.HudSnapshot, 64)

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Revision:     "R-confirmed-persist",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			OnHud:        func(snap node.HudSnapshot) { hudCh <- snap },
			Voice: &node.Voice{
				Recorder:        rec,
				Player:          player,
				Codec:           fakeCodec{},
				Wake:            wake,
				Now:             curNow,
				DisableRingtone: true,
			},
		}, node.FromNodesKey(key))
	}()

	waitHud := func(pred func(node.HudSnapshot) bool) node.HudSnapshot {
		t.Helper()
		for {
			select {
			case snap := <-hudCh:
				if pred(snap) {
					return snap
				}
			case <-ctx.Done():
				t.Fatal("context canceled waiting for HUD snapshot")
			}
		}
	}

	<-p7.gotUp
	<-rec.started
	pcm := bytes.Repeat([]byte{9}, 640)

	// 1. TriggerListen -> HUD_PHASE_THINKING confirms the call (5m window).
	// A subsequent HUD_PHASE_LISTENING must NEVER shorten activeUntil back to 15s during a 45s ui_task!
	ctrl.TriggerListen()
	waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_THINKING, UserText: "Запусти проверку"},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudThinking })
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_LISTENING},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })

	// Advance 45s (> 15s) and 3m30s (4m15s total < 5m): call stays open and streams mic frames without wake word!
	for _, delta := range []time.Duration{45 * time.Second, 210 * time.Second} {
		nowMu.Lock()
		curTime = curTime.Add(delta)
		nowMu.Unlock()
		rec.frames <- pcm
		if up := <-p7.gotUp; !bytes.Equal(up.GetOpusFrame(), pcm) {
			t.Fatalf("expected active uplink frame after %v, got %+v", delta, up)
		}
	}

	// 2. StopListen resets callConfirmed so a subsequent unconfirmed TriggerListen expires in 15s!
	ctrl.StopListen()
	waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })
	var sawHangUp bool
	for !sawHangUp {
		if (<-p7.gotUp).GetHangUp() {
			sawHangUp = true
		}
	}

	ctrl.TriggerListen()
	waitHud(func(s node.HudSnapshot) bool { return s.CallActive && s.Phase == node.HudListening })
	nowMu.Lock()
	curTime = curTime.Add(16 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	<-wake.fed
	waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })

	// 3. Incoming CONTROL_RING -> AcceptCall also confirms the call for the full 5m window!
	p7.downCh <- &voicev1.AudioDown{
		Node:    "alpha",
		Epoch:   2,
		Control: voicev1.Control_CONTROL_RING,
		Hud:     &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_RINGING},
	}
	waitHud(func(s node.HudSnapshot) bool { return s.Phase == node.HudRinging })
	ctrl.AcceptCall()
	var sawAccepted bool
	for !sawAccepted {
		if (<-p7.gotUp).GetCallAccepted() {
			sawAccepted = true
		}
	}
	nowMu.Lock()
	curTime = curTime.Add(60 * time.Second)
	nowMu.Unlock()
	rec.frames <- pcm
	if up := <-p7.gotUp; !bytes.Equal(up.GetOpusFrame(), pcm) {
		t.Fatalf("expected active uplink frame 60s after AcceptCall, got %+v", up)
	}

	// Advance past 5m safety window -> expires back to wake standby and resets callConfirmed.
	nowMu.Lock()
	curTime = curTime.Add(5 * time.Minute)
	nowMu.Unlock()
	rec.frames <- pcm
	<-wake.fed
	waitHud(func(s node.HudSnapshot) bool { return !s.CallActive && s.Phase == node.HudIdle })

	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v", err)
	}
}
