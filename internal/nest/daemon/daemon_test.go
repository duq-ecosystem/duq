package daemon_test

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

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nest/daemon"
	"github.com/duq-ecosystem/duq/internal/nest/link"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/pkg/node"
)

func dialLink(t *testing.T, l *link.Link) (*grpc.ClientConn, func()) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	srv.RegisterService(l.Service())
	go func() {
		if err := srv.Serve(lis); err != nil {
			t.Log(err)
		}
	}()
	conn, err := grpc.NewClient("passthrough:///buf",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	cleanup := sync.OnceFunc(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		srv.Stop()
	})
	t.Cleanup(cleanup)
	return conn, cleanup
}

// Pipeline: Nest daemon connects, answers info, and switches engine when tunnel closes
// Pipeline: A switch request is answered by the connected node.
// Pipeline: A switch that fails on the node returns its text.
// Pipeline: A failure of the node's handler is a remote error with its text.
// Pipeline: A switch that fails is logged by the node.
// Pipeline: A switch goes on when its tunnel ends
// Pipeline: A node that stops ends its switch
func TestPipelineNestDaemonConnectsAnswersInfoAndSwitchesEngineWhenTunnelCloses(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}

	l := link.New(keys, slog.New(slog.DiscardHandler))
	conn, stopCore := dialLink(t, l)

	switchedLogged := make(chan struct{})
	log := syncBuffer{onWrite: func(s string) {
		if strings.Contains(s, `"msg":"engine switched"`) {
			select {
			case <-switchedLogged:
			default:
				close(switchedLogged)
			}
		}
	}}
	ready := make(chan struct{})
	switching := make(chan struct{})
	releaseSwitch := make(chan struct{})
	switchedDone := make(chan struct{})
	var switchCtxErr error
	var failSwitch atomic.Bool

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(ctx, conn, daemon.Config{
			Revision: "rev-1",
			Log:      slog.New(slog.NewJSONHandler(&log, nil)),
			TellReady: func(context.Context) error {
				close(ready)
				return nil
			},
			SwitchEngine: func(sctx context.Context, engine string) error {
				if failSwitch.Load() {
					return errors.New("boom")
				}
				if engine == "wait" {
					close(switching)
					<-releaseSwitch
					switchCtxErr = sctx.Err()
					close(switchedDone)
					return nil
				}
				return nil
			},
		}, key)
	}()
	<-ready

	if ver, err := l.Version(t.Context(), "r1"); err != nil || ver != "rev-1" {
		t.Fatalf("Version() = (%q, %v), want rev-1", ver, err)
	}
	if err := l.SwitchEngine(t.Context(), "r2", "native"); err != nil {
		t.Fatalf("SwitchEngine(native) = %v", err)
	}

	failSwitch.Store(true)
	if err := l.SwitchEngine(t.Context(), "r3", "claude"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("SwitchEngine(boom) = %v, want boom", err)
	}
	failSwitch.Store(false)

	// Tunnel ends while switch is running -> switch continues in Run context.
	errCh := make(chan error, 1)
	go func() { errCh <- l.SwitchEngine(t.Context(), "r4", "wait") }()
	<-switching
	stopCore()
	if err := <-errCh; !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("SwitchEngine(wait) after core stop = %v, want ErrNotConnected", err)
	}
	close(releaseSwitch)
	<-switchedDone
	<-switchedLogged
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("daemon.Run exited with %v, want nil", err)
	}
	if switchCtxErr != nil {
		t.Fatalf("switch ctx ended prematurely: %v", switchCtxErr)
	}
	if !strings.Contains(log.String(), `"msg":"engine not switched"`) || !strings.Contains(log.String(), `"msg":"engine switched"`) {
		t.Fatalf("expected switch log lines, got:\n%s", log.String())
	}
}

type syncBuffer struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	onWrite func(string)
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	n, err := b.buf.Write(p)
	b.mu.Unlock()
	if b.onWrite != nil {
		b.onWrite(string(p))
	}
	return n, err
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestDaemonRefusedKeyEndsWithErrRefused(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	l := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
	conn, _ := dialLink(t, l)
	err = daemon.Run(t.Context(), conn, daemon.Config{
		Revision:     "rev-1",
		Log:          slog.New(slog.DiscardHandler),
		SwitchEngine: func(context.Context, string) error { return nil },
	}, key)
	if !errors.Is(err, daemon.ErrRefused) {
		t.Fatalf("daemon.Run with wrong key = %v, want ErrRefused", err)
	}
}

// Pipeline: Nest daemon executes command over reverse tunnel
func TestPipelineNestDaemonExecutesCommandOverReverseTunnel(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("ef", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}

	l := link.New(keys, slog.New(slog.DiscardHandler))
	conn, stopCore := dialLink(t, l)
	ready := make(chan struct{})
	execStarted := make(chan struct{}, 2)
	releaseDrop := make(chan struct{})
	dropDone := make(chan error, 1)
	cancelObs := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(ctx, conn, daemon.Config{
			Revision: "rev-exec",
			Log:      slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error {
				close(ready)
				return nil
			},
			SwitchEngine: func(context.Context, string) error { return nil },
			ExecCommand: func(ectx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
				switch req.Command {
				case "fail":
					return nest.ExecResult{}, errors.New("exec boom")
				case "timeout":
					return nest.ExecResult{}, context.DeadlineExceeded
				case "wait-cancel":
					execStarted <- struct{}{}
					<-ectx.Done()
					cancelObs <- ectx.Err()
					return nest.ExecResult{}, ectx.Err()
				case "wait-drop":
					execStarted <- struct{}{}
					<-releaseDrop
					dropDone <- ectx.Err()
					return nest.ExecResult{ExitCode: 0, Stdout: "survived"}, ectx.Err()
				}
				return nest.ExecResult{
					ExitCode:  2,
					Stdout:    req.RequestID + ":" + req.Command + "@" + req.Workdir,
					Stderr:    "warn",
					Truncated: req.TimeoutSeconds == 42 && req.Background,
				}, nil
			},
		}, key)
	}()
	<-ready

	got, err := l.ExecCommand(t.Context(), nest.ExecRequest{
		RequestID: "e1", Command: "uptime", Workdir: "/opt/duq", TimeoutSeconds: 42, Background: true,
	})
	if err != nil {
		t.Fatalf("ExecCommand() = %v, want nil", err)
	}
	want := nest.ExecResult{ExitCode: 2, Stdout: "e1:uptime@/opt/duq", Stderr: "warn", Truncated: true}
	if got != want {
		t.Fatalf("ExecCommand() = %+v, want %+v", got, want)
	}
	if _, err := l.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "e2", Command: "fail"}); err == nil || !strings.Contains(err.Error(), "exec boom") {
		t.Fatalf("ExecCommand(fail) = %v, want exec boom", err)
	}
	if _, err := l.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "e3", Command: "timeout"}); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("ExecCommand(timeout) = %v, want deadline error", err)
	}

	// Explicit caller RPC cancel while tunnel stays open MUST cancel exec context.
	rpcCtx, rpcCancel := context.WithCancel(t.Context())
	callErrCh := make(chan error, 1)
	go func() {
		_, cErr := l.ExecCommand(rpcCtx, nest.ExecRequest{RequestID: "e4", Command: "wait-cancel"})
		callErrCh <- cErr
	}()
	<-execStarted
	rpcCancel()
	if err := <-callErrCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("ExecCommand(wait-cancel) = %v, want context.Canceled", err)
	}
	if obsErr := <-cancelObs; !errors.Is(obsErr, context.Canceled) {
		t.Fatalf("handler ctx on open-tunnel cancel = %v, want context.Canceled", obsErr)
	}

	// Reverse-tunnel drop (core restart) MUST NOT cancel the running command context!
	dropCallCh := make(chan error, 1)
	go func() {
		_, cErr := l.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "e5", Command: "wait-drop"})
		dropCallCh <- cErr
	}()
	<-execStarted
	stopCore()
	if err := <-dropCallCh; !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("ExecCommand(wait-drop) after core stop = %v, want ErrNotConnected", err)
	}
	close(releaseDrop)
	if dropCtxErr := <-dropDone; dropCtxErr != nil {
		t.Fatalf("ExecCommand context canceled on tunnel drop: %v, want nil (survive core restart)", dropCtxErr)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("daemon.Run exited with %v", err)
	}
}

func TestDaemonExecUnconfiguredReturnsRemoteError(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("12", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l := link.New(keys, slog.New(slog.DiscardHandler))
	conn, _ := dialLink(t, l)
	ready := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(ctx, conn, daemon.Config{
			Revision:     "rev-unconf",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { close(ready); return nil },
			SwitchEngine: func(context.Context, string) error { return nil },
		}, key)
	}()
	<-ready

	if _, err := l.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "u1", Command: "ls"}); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("ExecCommand(unconfigured) = %v, want not configured", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("daemon.Run exited with %v", err)
	}
}

type memDaemonFiles struct {
	mu       sync.Mutex
	files    map[string][]byte
	modes    map[string]uint32
	partials map[string][]byte
}

func newMemDaemonFiles() *memDaemonFiles {
	return &memDaemonFiles{
		files:    make(map[string][]byte),
		modes:    make(map[string]uint32),
		partials: make(map[string][]byte),
	}
}

func (f *memDaemonFiles) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[path]
	if !ok {
		return nil, 0, 0, errors.New("file not found")
	}
	mode := f.modes[path]
	if mode == 0 {
		mode = 0o644
	}
	return io.NopCloser(bytes.NewReader(append([]byte(nil), data...))), int64(len(data)), mode, nil
}

func (f *memDaemonFiles) StatPartial(path string) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	part := f.partials[path]
	if len(part) == 0 {
		return 0, false, nil
	}
	return int64(len(part)), true, nil
}

func (f *memDaemonFiles) OpenWrite(path string, mode uint32, overwrite bool, offset int64) (node.AtomicWriter, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !overwrite {
		if _, ok := f.files[path]; ok {
			return nil, errors.New("destination already exists")
		}
	}
	var prefix []byte
	if offset > 0 {
		part := f.partials[path]
		if int64(len(part)) < offset {
			return nil, errors.New("short partial")
		}
		prefix = append([]byte(nil), part[:offset]...)
	}
	return &memAtomicWriter{store: f, path: path, mode: mode, offset: offset, buf: prefix}, nil
}

type memAtomicWriter struct {
	store  *memDaemonFiles
	path   string
	mode   uint32
	offset int64
	buf    []byte
}

func (w *memAtomicWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	return len(p), nil
}

func (w *memAtomicWriter) HashPrefix(dst io.Writer) (int64, error) {
	n, err := dst.Write(w.buf[:w.offset])
	return int64(n), err
}

func (w *memAtomicWriter) Commit() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	w.store.files[w.path] = append([]byte(nil), w.buf...)
	w.store.modes[w.path] = w.mode
	delete(w.store.partials, w.path)
	return nil
}

func (w *memAtomicWriter) Pause() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	w.store.partials[w.path] = append([]byte(nil), w.buf...)
	return nil
}

func (w *memAtomicWriter) Abort() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	delete(w.store.partials, w.path)
	return nil
}

func (f *memDaemonFiles) ListDir(_ context.Context, path string, _ bool, _ int32) (node.ListDirResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	prefix := strings.TrimRight(path, "/") + "/"
	var entries []node.DirEntry
	for p, data := range f.files {
		if strings.HasPrefix(p, prefix) {
			rel := strings.TrimPrefix(p, prefix)
			entries = append(entries, node.DirEntry{Path: p, Name: rel, Size: int64(len(data))})
		}
	}
	return node.ListDirResult{RootPath: path, Entries: entries}, nil
}

// Pipeline: Nest link and daemon stream ReadFile, WriteFile, StatPartial, and ListDir
func TestPipelineNestLinkAndDaemonStreamReadFileWriteFileStatPartialAndListDir(t *testing.T) {
	t.Parallel()
	key, err := nest.ParseKey(strings.Repeat("34", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}

	l := link.New(keys, slog.New(slog.DiscardHandler))
	connectedCh := make(chan struct{}, 1)
	unsub := l.OnConnect(func() {
		select {
		case connectedCh <- struct{}{}:
		default:
		}
	})
	defer unsub()

	conn, _ := dialLink(t, l)
	memFS := newMemDaemonFiles()
	memFS.files["/srv/existing.txt"] = []byte("hello")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(ctx, conn, daemon.Config{
			Revision:     "rev-files",
			Log:          slog.New(slog.DiscardHandler),
			SwitchEngine: func(context.Context, string) error { return nil },
			Files:        memFS,
			DirLister:    memFS,
		}, key)
	}()

	select {
	case <-connectedCh:
	case <-t.Context().Done():
		t.Fatal("timeout waiting for nest OnConnect event")
	}

	nesttest.FilesContract(t,
		func(*testing.T) nest.Files { return l },
		func(*testing.T) nest.Files { return link.New(secretstest.New(), slog.New(slog.DiscardHandler)) },
	)

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("daemon.Run exited with %v", err)
	}
}
