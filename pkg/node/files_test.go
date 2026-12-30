package node_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/pkg/node"
)

type memFileStore struct {
	mu       sync.Mutex
	files    map[string][]byte
	partials map[string][]byte
	aborted  int
	paused   int
}

func newMemFileStore(initial map[string][]byte) *memFileStore {
	cp := make(map[string][]byte, len(initial))
	for k, v := range initial {
		cp[k] = append([]byte(nil), v...)
	}
	return &memFileStore{files: cp, partials: map[string][]byte{}}
}

func (m *memFileStore) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.files[path]
	if !ok {
		return nil, 0, 0, errors.New("file not found")
	}
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), 0o644, nil
}

func (m *memFileStore) StatPartial(path string) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.partials[path]
	if !ok {
		return 0, false, nil
	}
	return int64(len(data)), true, nil
}

func (m *memFileStore) OpenWrite(path string, _ uint32, overwrite bool, offset int64) (node.AtomicWriter, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !overwrite {
		if _, exists := m.files[path]; exists {
			return nil, errors.New("destination already exists")
		}
	}
	w := &memAtomicWriter{store: m, path: path, offset: offset}
	if offset > 0 {
		part, ok := m.partials[path]
		if !ok || int64(len(part)) < offset {
			return nil, errors.New("partial missing for resume")
		}
		w.buf.Write(part[:offset])
	}
	return w, nil
}

type memAtomicWriter struct {
	store  *memFileStore
	path   string
	offset int64
	buf    bytes.Buffer
}

func (w *memAtomicWriter) HashPrefix(dst io.Writer) (int64, error) {
	if w.offset == 0 {
		return 0, nil
	}
	n, err := dst.Write(w.buf.Bytes()[:w.offset])
	return int64(n), err
}

func (w *memAtomicWriter) Write(p []byte) (int, error) { return w.buf.Write(p) }

func (w *memAtomicWriter) Commit() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	w.store.files[w.path] = append([]byte(nil), w.buf.Bytes()...)
	delete(w.store.partials, w.path)
	return nil
}

func (w *memAtomicWriter) Pause() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	w.store.partials[w.path] = append([]byte(nil), w.buf.Bytes()...)
	w.store.paused++
	return nil
}

func (w *memAtomicWriter) Abort() error {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	delete(w.store.partials, w.path)
	w.store.aborted++
	return nil
}

func mustKey(t *testing.T, raw string) nodes.Key {
	t.Helper()
	k, err := nodes.ParseKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func dialCoreConn(t *testing.T, c *core) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///core",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return c.listener.Load().DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("conn.Close: %v", err)
		}
	})
	return conn
}

func startTestNode(t *testing.T, c *core, name string, key nodes.Key, store node.FileStore) {
	t.Helper()
	ready := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	conn := dialCoreConn(t, c)
	go func() {
		done <- node.Run(ctx, conn, node.Node{
			Name:      node.FromNodesName(nodestest.Name(t, name)),
			Revision:  "test",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { ready <- struct{}{}; return nil },
			Files:     store,
		}, node.FromNodesKey(key))
	}()
	<-ready
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("node %s Run: %v", name, err)
		}
	})
}

// Pipeline: Node streams file read and atomic write with SHA-256 verification
// Pipeline: Core relays streaming file transfer between two nodes
func TestPipelineCoreRelaysStreamingFileTransferBetweenTwoNodes(t *testing.T) {
	t.Parallel()

	keys := secretstest.New()
	keyA := mustKey(t, strings.Repeat("a1", 32))
	keyB := mustKey(t, strings.Repeat("b2", 32))
	if err := keys.Put(t.Context(), secrets.Node("alpha"), keyA.Hash()); err != nil {
		t.Fatal(err)
	}
	if err := keys.Put(t.Context(), secrets.Node("beta"), keyB.Hash()); err != nil {
		t.Fatal(err)
	}

	// Build a multi-chunk payload (> 2.5 MiB so it spans 3 x 1 MiB chunks).
	payload := bytes.Repeat([]byte("0123456789abcdef"), 165_000)
	wantSum := sha256.Sum256(payload)
	wantHex := hex.EncodeToString(wantSum[:])

	srcStore := newMemFileStore(map[string][]byte{"/data/big.bin": payload})
	dstStore := newMemFileStore(nil)

	c := newIdleCore()
	l := link.New(keys, slog.New(slog.DiscardHandler))
	desc, impl := l.Service()
	c.serve(t, l.Authenticate, desc, impl)

	startTestNode(t, c, "alpha", keyA, srcStore)
	startTestNode(t, c, "beta", keyB, dstStore)

	res, err := l.Transfer(t.Context(), nodestest.Name(t, "alpha"), "/data/big.bin", nodestest.Name(t, "beta"), "/out/big.bin", false, "req-1")
	if err != nil {
		t.Fatalf("Transfer() error = %v", err)
	}
	if res.BytesWritten != int64(len(payload)) || res.SHA256 != wantHex {
		t.Fatalf("Transfer() = %+v, want bytes=%d sha256=%s", res, len(payload), wantHex)
	}
	dstStore.mu.Lock()
	got := dstStore.files["/out/big.bin"]
	dstStore.mu.Unlock()
	if !bytes.Equal(got, payload) {
		t.Fatalf("destination file mismatch: len=%d, want %d", len(got), len(payload))
	}

	// Overwrite=false should refuse replacing an existing destination.
	if _, err := l.Transfer(t.Context(), nodestest.Name(t, "alpha"), "/data/big.bin", nodestest.Name(t, "beta"), "/out/big.bin", false, "req-2"); err == nil {
		t.Fatal("Transfer(overwrite=false) expected error on existing file")
	}
	// Overwrite=true should succeed.
	if _, err := l.Transfer(t.Context(), nodestest.Name(t, "alpha"), "/data/big.bin", nodestest.Name(t, "beta"), "/out/big.bin", true, "req-3"); err != nil {
		t.Fatalf("Transfer(overwrite=true) error = %v", err)
	}
}

// Pipeline: Interrupted transfer resumes from partial bytes and verifies full-file SHA-256
func TestPipelineInterruptedTransferResumesFromPartialBytes(t *testing.T) {
	t.Parallel()

	keys := secretstest.New()
	keyA := mustKey(t, strings.Repeat("d4", 32))
	keyB := mustKey(t, strings.Repeat("e5", 32))
	if err := keys.Put(t.Context(), secrets.Node("srcnode"), keyA.Hash()); err != nil {
		t.Fatal(err)
	}
	if err := keys.Put(t.Context(), secrets.Node("dstnode"), keyB.Hash()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("resumable-block-"), 100_000) // ~1.6 MiB
	wantSum := sha256.Sum256(payload)
	wantHex := hex.EncodeToString(wantSum[:])

	srcStore := newMemFileStore(map[string][]byte{"/data/video.bin": payload})
	dstStore := newMemFileStore(nil)
	// Pre-seed partial transfer with the first 700 KiB already on disk.
	dstStore.partials["/out/video.bin"] = append([]byte(nil), payload[:700<<10]...)

	c := newIdleCore()
	l := link.New(keys, slog.New(slog.DiscardHandler))
	desc, impl := l.Service()
	c.serve(t, l.Authenticate, desc, impl)

	startTestNode(t, c, "srcnode", keyA, srcStore)
	startTestNode(t, c, "dstnode", keyB, dstStore)

	res, err := l.Transfer(t.Context(), nodestest.Name(t, "srcnode"), "/data/video.bin", nodestest.Name(t, "dstnode"), "/out/video.bin", false, "req-resume")
	if err != nil {
		t.Fatalf("Transfer(resume) error = %v", err)
	}
	if res.BytesWritten != int64(len(payload)) || res.SHA256 != wantHex {
		t.Fatalf("Transfer(resume) = %+v, want bytes=%d sha256=%s", res, len(payload), wantHex)
	}
	dstStore.mu.Lock()
	got := dstStore.files["/out/video.bin"]
	_, partLeft := dstStore.partials["/out/video.bin"]
	dstStore.mu.Unlock()
	if !bytes.Equal(got, payload) || partLeft {
		t.Fatalf("resumed file mismatch or partial left behind (partLeft=%v)", partLeft)
	}
}

// Pipeline: WriteFile rejects digest mismatch and cleans temporary file
func TestPipelineWriteFileRejectsDigestMismatchAndCleansTemporaryFile(t *testing.T) {
	t.Parallel()

	keys := secretstest.New()
	keyB := mustKey(t, strings.Repeat("c3", 32))
	if err := keys.Put(t.Context(), secrets.Node("gamma"), keyB.Hash()); err != nil {
		t.Fatal(err)
	}

	dstStore := newMemFileStore(nil)
	c := newIdleCore()
	l := link.New(keys, slog.New(slog.DiscardHandler))
	desc, impl := l.Service()
	c.serve(t, l.Authenticate, desc, impl)

	startTestNode(t, c, "gamma", keyB, dstStore)

	if _, err := l.Transfer(t.Context(), nodestest.Name(t, "gamma"), "/missing.bin", nodestest.Name(t, "gamma"), "/out.bin", false, "req-miss"); err == nil {
		t.Fatal("Transfer(missing) expected error")
	}

	srv := grpc.NewServer()
	svc := node.NewFileServiceForTest(dstStore, slog.New(slog.DiscardHandler))
	nodev1.RegisterNodeServiceServer(srv, svc)
	c2 := newIdleCore()
	go func() {
		if err := srv.Serve(c2.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(srv.Stop)

	client := nodev1.NewNodeServiceClient(dialCoreConn(t, c2))
	stream, err := client.WriteFile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&nodev1.WriteFileRequest{
		Path:      "/bad.bin",
		Overwrite: true,
		Data:      []byte("corrupted-data"),
		Sha256:    strings.Repeat("0", 64),
		Eof:       true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.CloseAndRecv(); err == nil {
		t.Fatal("WriteFile(bad sha256) expected error")
	}
	dstStore.mu.Lock()
	_, exists := dstStore.files["/bad.bin"]
	aborted := dstStore.aborted
	dstStore.mu.Unlock()
	if exists {
		t.Fatal("corrupted file must not be committed")
	}
	if aborted != 1 {
		t.Fatalf("aborted = %d, want 1", aborted)
	}

	// Empty path, invalid offset, and missing eof (paused partial) error paths.
	readEmpty, err := client.ReadFile(t.Context(), &nodev1.ReadFileRequest{Path: ""})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readEmpty.Recv(); err == nil {
		t.Fatal("ReadFile(empty path) expected error")
	}
	readNeg, err := client.ReadFile(t.Context(), &nodev1.ReadFileRequest{Path: "/empty.bin", Offset: -1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readNeg.Recv(); err == nil {
		t.Fatal("ReadFile(negative offset) expected error")
	}
	if _, err := client.StatPartial(t.Context(), &nodev1.StatPartialRequest{Path: ""}); err == nil {
		t.Fatal("StatPartial(empty path) expected error")
	}
	writeNeg, err := client.WriteFile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := writeNeg.Send(&nodev1.WriteFileRequest{Path: "/neg.bin", Offset: -1}); err != nil {
		t.Fatal(err)
	}
	if _, err := writeNeg.CloseAndRecv(); err == nil {
		t.Fatal("WriteFile(negative offset) expected error")
	}

	writeNoEOF, err := client.WriteFile(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := writeNoEOF.Send(&nodev1.WriteFileRequest{Path: "/noeof.bin", Overwrite: true, Data: []byte("partial-ok")}); err != nil {
		t.Fatal(err)
	}
	if _, err := writeNoEOF.CloseAndRecv(); err == nil {
		t.Fatal("WriteFile(missing eof) expected error")
	}
	st, err := client.StatPartial(t.Context(), &nodev1.StatPartialRequest{Path: "/noeof.bin"})
	if err != nil || !st.GetExists() || st.GetBytesWritten() != 10 {
		t.Fatalf("StatPartial(paused) = %+v, %v", st, err)
	}

	// Empty 0-byte file transfer round-trip and OutOfRange offset.
	dstStore.mu.Lock()
	dstStore.files["/empty.bin"] = nil
	dstStore.mu.Unlock()
	readZero, err := client.ReadFile(t.Context(), &nodev1.ReadFileRequest{Path: "/empty.bin"})
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := readZero.Recv()
	if err != nil || !chunk.GetEof() || chunk.GetSha256() == "" {
		t.Fatalf("ReadFile(empty) = %+v, %v", chunk, err)
	}
	readOOR, err := client.ReadFile(t.Context(), &nodev1.ReadFileRequest{Path: "/empty.bin", Offset: 10})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readOOR.Recv(); err == nil {
		t.Fatal("ReadFile(offset > size) expected error")
	}

	// Nil FileStore returns Unimplemented for ReadFile, WriteFile, and StatPartial.
	nilSrv := grpc.NewServer()
	nodev1.RegisterNodeServiceServer(nilSrv, node.NewFileServiceForTest(nil, slog.New(slog.DiscardHandler)))
	c3 := newIdleCore()
	go func() {
		if err := nilSrv.Serve(c3.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(nilSrv.Stop)
	nilClient := nodev1.NewNodeServiceClient(dialCoreConn(t, c3))
	if _, err := nilClient.StatPartial(t.Context(), &nodev1.StatPartialRequest{Path: "/a"}); err == nil {
		t.Fatal("StatPartial(nil store) expected error")
	}
	if rNil, err := nilClient.ReadFile(t.Context(), &nodev1.ReadFileRequest{Path: "/a"}); err == nil {
		if _, err := rNil.Recv(); err == nil {
			t.Fatal("ReadFile(nil store) expected error")
		}
	}
	if wNil, err := nilClient.WriteFile(t.Context()); err == nil {
		if _, err := wNil.CloseAndRecv(); err == nil {
			t.Fatal("WriteFile(nil store) expected error")
		}
	}

	// Nil logger falls back to slog.DiscardHandler without panicking on ReadFile or WriteFile.
	nilLogSrv := grpc.NewServer()
	nodev1.RegisterNodeServiceServer(nilLogSrv, node.NewFileServiceForTest(dstStore, nil))
	c4 := newIdleCore()
	go func() {
		if err := nilLogSrv.Serve(c4.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(nilLogSrv.Stop)
	nilLogClient := nodev1.NewNodeServiceClient(dialCoreConn(t, c4))
	rNilLog, err := nilLogClient.ReadFile(t.Context(), &nodev1.ReadFileRequest{Path: "/empty.bin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rNilLog.Recv(); err != nil {
		t.Fatalf("ReadFile(nil log) = %v", err)
	}
}
