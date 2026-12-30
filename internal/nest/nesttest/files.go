package nesttest

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nest"
)

const memChunkSize = 64 << 10

var _ nest.Files = (*Memory)(nil)

// PutFile stores an in-memory file at p on m (regardless of connection state).
func (m *Memory) PutFile(p string, data []byte, mode uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.files == nil {
		m.files = make(map[string]memFile)
	}
	if mode == 0 {
		mode = 0o644
	}
	m.files[cleanSlashPath(p)] = memFile{data: slices.Clone(data), mode: mode}
}

// GetFile returns the committed in-memory file bytes and mode at p on m.
func (m *Memory) GetFile(p string) ([]byte, uint32, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[cleanSlashPath(p)]
	if !ok {
		return nil, 0, false
	}
	return slices.Clone(f.data), f.mode, true
}

// PutPartial stores an uncommitted .duqpart prefix at p on m for testing resume.
func (m *Memory) PutPartial(p string, data []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.partials == nil {
		m.partials = make(map[string][]byte)
	}
	m.partials[cleanSlashPath(p)] = slices.Clone(data)
}

// StatPartial returns the byte count of any persisted partial transfer at p.
func (m *Memory) StatPartial(ctx context.Context, _, p string) (int64, bool, error) {
	if err := m.checkReady(ctx); err != nil {
		return 0, false, err
	}
	if strings.TrimSpace(p) == "" {
		return 0, false, &nest.RemoteError{Cause: "path is required"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	part := m.partials[cleanSlashPath(p)]
	if len(part) == 0 {
		return 0, false, nil
	}
	return int64(len(part)), true, nil
}

// ReadFile opens an in-memory chunked reader for p starting at offset.
func (m *Memory) ReadFile(ctx context.Context, _, p string, offset int64) (nest.FileReader, error) {
	if err := m.checkReady(ctx); err != nil {
		return nil, err
	}
	if strings.TrimSpace(p) == "" {
		return nil, &nest.RemoteError{Cause: "path is required"}
	}
	if offset < 0 {
		return nil, &nest.RemoteError{Cause: "offset must be non-negative"}
	}
	clean := cleanSlashPath(p)
	m.mu.Lock()
	f, ok := m.files[clean]
	m.mu.Unlock()
	if !ok {
		return nil, &nest.RemoteError{Cause: fmt.Sprintf("open %q: file does not exist", clean)}
	}
	total := int64(len(f.data))
	if offset > total {
		return nil, &nest.RemoteError{Cause: fmt.Sprintf("offset %d exceeds file size %d", offset, total)}
	}
	sum := sha256.Sum256(f.data)
	return &memReader{
		ctx:    ctx,
		mem:    m,
		data:   slices.Clone(f.data[offset:]),
		total:  total,
		mode:   f.mode,
		sha256: hex.EncodeToString(sum[:]),
		first:  true,
	}, nil
}

type memReader struct {
	ctx    context.Context //nolint:containedctx // stream reader obeys the call context.
	mem    *Memory
	data   []byte
	pos    int
	total  int64
	mode   uint32
	sha256 string
	first  bool
	done   bool
	closed bool
}

func (r *memReader) Recv() (nest.FileChunk, error) {
	if r.closed {
		return nest.FileChunk{}, io.EOF
	}
	if err := r.mem.checkReady(r.ctx); err != nil {
		return nest.FileChunk{}, err
	}
	if r.done {
		return nest.FileChunk{}, io.EOF
	}
	if r.pos >= len(r.data) {
		r.done = true
		chunk := nest.FileChunk{EOF: true, SHA256: r.sha256}
		if r.first {
			chunk.TotalSize = r.total
			chunk.Mode = r.mode
			r.first = false
		}
		return chunk, nil
	}
	end := min(r.pos+memChunkSize, len(r.data))
	slice := slices.Clone(r.data[r.pos:end])
	r.pos = end
	chunk := nest.FileChunk{Data: slice}
	if r.first {
		chunk.TotalSize = r.total
		chunk.Mode = r.mode
		r.first = false
	}
	return chunk, nil
}

func (r *memReader) Close() error {
	r.closed = true
	return nil
}

// WriteFile starts an in-memory resumable atomic write for open.Path from open.Offset.
func (m *Memory) WriteFile(ctx context.Context, open nest.WriteOpen) (nest.FileWriter, error) {
	if err := m.checkReady(ctx); err != nil {
		return nil, err
	}
	if strings.TrimSpace(open.Path) == "" {
		return nil, &nest.RemoteError{Cause: "path is required"}
	}
	if open.Offset < 0 {
		return nil, &nest.RemoteError{Cause: "offset must be non-negative"}
	}
	clean := cleanSlashPath(open.Path)
	m.mu.Lock()
	defer m.mu.Unlock()
	if !open.Overwrite {
		if _, exists := m.files[clean]; exists {
			return nil, &nest.RemoteError{Cause: fmt.Sprintf("destination %q already exists", clean)}
		}
	}
	var prefix []byte
	if open.Offset > 0 {
		part := m.partials[clean]
		if int64(len(part)) < open.Offset {
			return nil, &nest.RemoteError{Cause: fmt.Sprintf("partial file has %d bytes, cannot resume at %d", len(part), open.Offset)}
		}
		prefix = slices.Clone(part[:open.Offset])
	}
	if m.partials == nil {
		m.partials = make(map[string][]byte)
	}
	m.partials[clean] = slices.Clone(prefix)
	mode := open.Mode
	if mode == 0 {
		mode = 0o600
	}
	return &memWriter{
		ctx:  ctx,
		mem:  m,
		path: clean,
		mode: mode,
		buf:  prefix,
	}, nil
}

type memWriter struct {
	ctx      context.Context //nolint:containedctx // stream writer obeys the call context.
	mem      *Memory
	path     string
	mode     uint32
	buf      []byte
	sawEOF   bool
	expected string
	closed   bool
}

func (w *memWriter) Send(chunk nest.WriteChunk) error {
	if w.closed {
		return errors.New("stream already closed")
	}
	if err := w.mem.checkReady(w.ctx); err != nil {
		return err
	}
	if len(chunk.Data) > 0 {
		w.buf = append(w.buf, chunk.Data...)
		w.mem.mu.Lock()
		w.mem.partials[w.path] = slices.Clone(w.buf)
		w.mem.mu.Unlock()
	}
	if chunk.EOF {
		w.sawEOF = true
		w.expected = chunk.SHA256
	}
	return nil
}

func (w *memWriter) CloseAndRecv() (nest.WriteResult, error) {
	w.closed = true
	if err := w.mem.checkReady(w.ctx); err != nil {
		return nest.WriteResult{}, err
	}
	if !w.sawEOF {
		return nest.WriteResult{}, &nest.RemoteError{Cause: "stream ended before final eof chunk"}
	}
	sum := sha256.Sum256(w.buf)
	actual := hex.EncodeToString(sum[:])
	w.mem.mu.Lock()
	defer w.mem.mu.Unlock()
	if w.expected != "" && actual != w.expected {
		delete(w.mem.partials, w.path)
		return nest.WriteResult{}, fmt.Errorf("%w: %w", nest.ErrDigestMismatch, &nest.RemoteError{Cause: "sha256 mismatch"})
	}
	if w.mem.files == nil {
		w.mem.files = make(map[string]memFile)
	}
	w.mem.files[w.path] = memFile{data: slices.Clone(w.buf), mode: w.mode}
	delete(w.mem.partials, w.path)
	return nest.WriteResult{BytesWritten: int64(len(w.buf)), SHA256: actual}, nil
}

// ListDir returns bounded directory entries under dirPath from m's in-memory files or Peer.ListDirFunc.
func (m *Memory) ListDir(ctx context.Context, _, dirPath string, recursive bool, maxEntries int32) (nest.ListDirResult, error) {
	if err := m.checkReady(ctx); err != nil {
		return nest.ListDirResult{}, err
	}
	m.mu.Lock()
	fn := m.peer.ListDirFunc
	files := make(map[string]memFile, len(m.files))
	for k, v := range m.files {
		files[k] = v
	}
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, dirPath, recursive, maxEntries)
	}
	return listMemDir(files, dirPath, recursive, maxEntries)
}

func listMemDir(files map[string]memFile, rawPath string, recursive bool, maxEntries int32) (nest.ListDirResult, error) {
	root := cleanSlashPath(rawPath)
	if _, isFile := files[root]; isFile {
		return nest.ListDirResult{}, &nest.RemoteError{Cause: fmt.Sprintf("%q is not a directory", root)}
	}
	prefix := root + "/"
	if root == "/" {
		prefix = "/"
	}
	entriesMap := make(map[string]nest.DirEntry)
	sawAny := false
	for p, f := range files {
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		sawAny = true
		rel := strings.TrimPrefix(p, prefix)
		if rel == "" {
			continue
		}
		collectMemDirEntry(entriesMap, root, rel, int64(len(f.data)), recursive)
	}
	if !sawAny {
		return nest.ListDirResult{}, &nest.RemoteError{Cause: fmt.Sprintf("directory %q does not exist", root)}
	}
	all := make([]nest.DirEntry, 0, len(entriesMap))
	for _, e := range entriesMap {
		all = append(all, e)
	}
	slices.SortFunc(all, func(a, b nest.DirEntry) int { return cmp.Compare(a.Path, b.Path) })
	limit := int(maxEntries)
	if limit <= 0 {
		limit = 500
	}
	truncated := len(all) > limit
	if truncated {
		all = all[:limit]
	}
	return nest.ListDirResult{RootPath: root, Entries: all, Truncated: truncated}, nil
}

func collectMemDirEntry(dst map[string]nest.DirEntry, root, rel string, size int64, recursive bool) {
	parts := strings.Split(rel, "/")
	if !recursive {
		childPath := joinSlashPath(root, parts[0])
		if len(parts) > 1 {
			dst[childPath] = nest.DirEntry{Path: childPath, Name: parts[0], IsDir: true}
			return
		}
		dst[childPath] = nest.DirEntry{Path: childPath, Name: parts[0], Size: size}
		return
	}
	cur := root
	for i := range len(parts) - 1 {
		cur = joinSlashPath(cur, parts[i])
		dst[cur] = nest.DirEntry{Path: cur, Name: parts[i], IsDir: true}
	}
	full := joinSlashPath(root, rel)
	dst[full] = nest.DirEntry{Path: full, Name: parts[len(parts)-1], Size: size}
}

func (m *Memory) checkReady(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return nest.ErrNotConnected
	}
	if m.peer.Cause != "" {
		return &nest.RemoteError{Cause: m.peer.Cause}
	}
	return nil
}

func cleanSlashPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return "/root"
	}
	cleaned := path.Clean(strings.ReplaceAll(trimmed, "\\", "/"))
	if !strings.HasPrefix(cleaned, "/") {
		return "/" + cleaned
	}
	return cleaned
}

func joinSlashPath(base, elem string) string {
	if base == "/" {
		return "/" + elem
	}
	return base + "/" + elem
}

// FilesContract runs the suite of tests every nest.Files implementation must pass.
func FilesContract(t *testing.T, connected func(t *testing.T) nest.Files, disconnected func(t *testing.T) nest.Files) {
	t.Helper()
	t.Run("disconnected", func(t *testing.T) {
		contractDisconnectedFiles(t, disconnected(t))
	})
	t.Run("partial_resume_read_list_and_digest", func(t *testing.T) {
		f := connected(t)
		payload := []byte("0123456789abcdef-server-nest-resumable-stream")
		sum := sha256.Sum256(payload)
		hexSum := hex.EncodeToString(sum[:])

		contractWriteAndResume(t, f, payload, hexSum)
		contractDigestMismatch(t, f)
		contractReadAndList(t, f, payload, hexSum)
	})
}

func contractDisconnectedFiles(t *testing.T, f nest.Files) {
	t.Helper()
	if _, _, err := f.StatPartial(t.Context(), "r1", "/srv/a.bin"); !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("StatPartial(disconnected) = %v, want ErrNotConnected", err)
	}
	if _, err := f.ReadFile(t.Context(), "r2", "/srv/a.bin", 0); !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("ReadFile(disconnected) = %v, want ErrNotConnected", err)
	}
	if _, err := f.WriteFile(t.Context(), nest.WriteOpen{RequestID: "r3", Path: "/srv/a.bin", Overwrite: true}); !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("WriteFile(disconnected) = %v, want ErrNotConnected", err)
	}
	if _, err := f.ListDir(t.Context(), "r4", "/srv", true, 100); !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("ListDir(disconnected) = %v, want ErrNotConnected", err)
	}
}

func contractWriteAndResume(t *testing.T, f nest.Files, payload []byte, hexSum string) {
	t.Helper()
	w1, err := f.WriteFile(t.Context(), nest.WriteOpen{
		RequestID: "w1", Path: "/srv/sub/data.bin", Mode: 0o644, Overwrite: true, Offset: 0,
	})
	if err != nil {
		t.Fatalf("WriteFile(w1) = %v", err)
	}
	if err := w1.Send(nest.WriteChunk{Data: payload[:16]}); err != nil {
		t.Fatalf("Send(partial) = %v", err)
	}
	if _, err := w1.CloseAndRecv(); err == nil {
		t.Fatal("CloseAndRecv without EOF expected error")
	}
	off, exists, err := f.StatPartial(t.Context(), "s1", "/srv/sub/data.bin")
	if err != nil || !exists || off != 16 {
		t.Fatalf("StatPartial() = (%d, %t, %v), want (16, true, nil)", off, exists, err)
	}

	w2, err := f.WriteFile(t.Context(), nest.WriteOpen{
		RequestID: "w2", Path: "/srv/sub/data.bin", Mode: 0o644, Overwrite: true, Offset: off,
	})
	if err != nil {
		t.Fatalf("WriteFile(w2) = %v", err)
	}
	if err := w2.Send(nest.WriteChunk{Data: payload[16:], SHA256: hexSum, EOF: true}); err != nil {
		t.Fatalf("Send(rest) = %v", err)
	}
	wres, err := w2.CloseAndRecv()
	if err != nil || wres.BytesWritten != int64(len(payload)) || wres.SHA256 != hexSum {
		t.Fatalf("CloseAndRecv(w2) = (%+v, %v), want %d bytes %s", wres, err, len(payload), hexSum)
	}
}

func contractDigestMismatch(t *testing.T, f nest.Files) {
	t.Helper()
	wBad, err := f.WriteFile(t.Context(), nest.WriteOpen{
		RequestID: "w-bad", Path: "/srv/sub/bad.bin", Mode: 0o644, Overwrite: true,
	})
	if err != nil {
		t.Fatalf("WriteFile(w-bad) = %v", err)
	}
	if err := wBad.Send(nest.WriteChunk{Data: []byte("abc"), SHA256: strings.Repeat("0", 64), EOF: true}); err != nil {
		t.Fatalf("Send(bad) = %v", err)
	}
	if _, err := wBad.CloseAndRecv(); !errors.Is(err, nest.ErrDigestMismatch) {
		t.Fatalf("CloseAndRecv(bad digest) = %v, want ErrDigestMismatch", err)
	}
}

func contractReadAndList(t *testing.T, f nest.Files, payload []byte, hexSum string) {
	t.Helper()
	r, err := f.ReadFile(t.Context(), "rd1", "/srv/sub/data.bin", 10)
	if err != nil {
		t.Fatalf("ReadFile() = %v", err)
	}
	got, gotSHA, gotTotal := drainContractReader(t, r)
	if err := r.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if string(got) != string(payload[10:]) || gotSHA != hexSum || gotTotal != int64(len(payload)) {
		t.Fatalf("ReadFile(offset=10) got=%q sha=%q total=%d", got, gotSHA, gotTotal)
	}
	dirRes, err := f.ListDir(t.Context(), "ld1", "/srv", true, 100)
	if err != nil || len(dirRes.Entries) < 2 {
		t.Fatalf("ListDir(/srv) = (%+v, %v)", dirRes, err)
	}
}

func drainContractReader(t *testing.T, r nest.FileReader) ([]byte, string, int64) {
	t.Helper()
	var got []byte
	var gotSHA string
	var gotTotal int64
	for {
		ch, err := r.Recv()
		if errors.Is(err, io.EOF) {
			return got, gotSHA, gotTotal
		}
		if err != nil {
			t.Fatalf("Recv() = %v", err)
		}
		if ch.TotalSize > 0 {
			gotTotal = ch.TotalSize
		}
		got = append(got, ch.Data...)
		if ch.EOF {
			return got, ch.SHA256, gotTotal
		}
	}
}
