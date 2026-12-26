package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

type pipeListener struct {
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
	addr   net.Addr
}

func newPipeListener(addr string) *pipeListener {
	return &pipeListener{
		ch:     make(chan net.Conn, 4),
		closed: make(chan struct{}),
		addr:   pipeAddr(addr),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr                { return l.addr }
func (l *pipeListener) SetDeadline(_ time.Time) error { return nil }

type memQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    bytes.Buffer
	closed bool
}

func newMemQueue() *memQueue {
	q := &memQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *memQueue) write(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return 0, net.ErrClosed
	}
	n, err := q.buf.Write(p)
	q.cond.Broadcast()
	return n, err
}

func (q *memQueue) read(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.buf.Len() == 0 && !q.closed {
		q.cond.Wait()
	}
	if q.buf.Len() > 0 {
		return q.buf.Read(p)
	}
	return 0, io.EOF
}

func (q *memQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

type memConn struct {
	r *memQueue
	w *memQueue
}

func memPipe() (net.Conn, net.Conn) {
	a, b := newMemQueue(), newMemQueue()
	return &memConn{r: a, w: b}, &memConn{r: b, w: a}
}

func (c *memConn) Read(p []byte) (int, error)         { return c.r.read(p) }
func (c *memConn) Write(p []byte) (int, error)        { return c.w.write(p) }
func (c *memConn) LocalAddr() net.Addr                { return pipeAddr("mem") }
func (c *memConn) RemoteAddr() net.Addr               { return pipeAddr("mem") }
func (c *memConn) SetDeadline(_ time.Time) error      { return nil }
func (c *memConn) SetReadDeadline(_ time.Time) error  { return nil }
func (c *memConn) SetWriteDeadline(_ time.Time) error { return nil }
func (c *memConn) Close() error {
	c.w.close()
	c.r.close()
	return nil
}

func (l *pipeListener) dial(ctx context.Context, _ string, cfg *tls.Config) (net.Conn, error) {
	srvEnd, cliEnd := memPipe()
	select {
	case l.ch <- srvEnd:
	case <-l.closed:
		if err := errors.Join(srvEnd.Close(), cliEnd.Close()); err != nil {
			return nil, err
		}
		return nil, net.ErrClosed
	case <-ctx.Done():
		if err := errors.Join(srvEnd.Close(), cliEnd.Close()); err != nil {
			return nil, err
		}
		return nil, ctx.Err()
	}
	tlsConn := tls.Client(cliEnd, cfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = tlsConn.Close() //nolint:errcheck // best-effort close after handshake error.
		return nil, err
	}
	return tlsConn, nil
}

func closeQuiet(t *testing.T, c interface{ Close() error }) {
	t.Helper()
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
}

// Pipeline: Source node opens ephemeral TLS listener with SPKI pin and local addresses
func TestPipelineSourceNodeOpensEphemeralTLSListenerWithSPKIPinAndLocalAddresses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "video.bin")
	payload := []byte("hello lan direct transfer")
	if err := os.WriteFile(srcPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	ln := newPipeListener("0.0.0.0:45123")
	closeQuiet(t, ln)

	tr := DirectTransport{
		Listen: func(context.Context, string) (net.Listener, error) { return ln, nil },
		InterfaceAddrs: func() ([]net.Addr, error) {
			return []net.Addr{
				&net.IPNet{IP: net.IPv4(127, 0, 0, 1)},
				&net.IPNet{IP: net.IPv4(169, 254, 1, 2)},
				&net.IPNet{IP: net.IPv4(100, 64, 1, 5)},
				&net.IPNet{IP: net.IPv4(100, 127, 255, 254)},
				&net.IPNet{IP: net.IPv4(192, 168, 1, 42)},
				&net.IPAddr{IP: net.IPv4(100, 63, 1, 1)},
				&net.IPAddr{IP: net.IPv4(100, 128, 1, 1)},
				&net.IPAddr{IP: net.IPv4(203, 0, 113, 9)},
			}, nil
		},
	}

	sess, err := tr.OpenDirectRead(t.Context(), srcPath, 0, strings.Repeat("a", 64), 0)
	if err != nil {
		t.Fatalf("OpenDirectRead() error = %v", err)
	}
	wantAddrs := []string{"100.64.1.5:45123", "100.127.255.254:45123", "192.168.1.42:45123", "100.63.1.1:45123", "100.128.1.1:45123", "203.0.113.9:45123", "127.0.0.1:45123"}
	if strings.Join(sess.Addresses, ",") != strings.Join(wantAddrs, ",") {
		t.Fatalf("Addresses = %v, want %v", sess.Addresses, wantAddrs)
	}
	rawPin, err := base64.StdEncoding.DecodeString(sess.TLSPin)
	if err != nil || len(rawPin) != sha256.Size {
		t.Fatalf("invalid TLSPin %q (err=%v)", sess.TLSPin, err)
	}
	if sess.TotalSize != int64(len(payload)) || sess.Mode != 0o600 {
		t.Fatalf("session metadata = %+v", sess)
	}

	// Out-of-range offset and invalid arguments are refused without leaking a listener.
	if _, err := tr.OpenDirectRead(t.Context(), srcPath, int64(len(payload)+1), "tok", 30); !errors.Is(err, ErrDirectOutOfRange) {
		t.Fatalf("OpenDirectRead(OOR) = %v, want ErrDirectOutOfRange", err)
	}
	if _, err := tr.OpenDirectRead(t.Context(), "", 0, "tok", 30); err == nil {
		t.Fatal("OpenDirectRead(empty path) expected error")
	}
	if _, err := tr.OpenDirectRead(t.Context(), filepath.Join(dir, "missing"), 0, "tok", 30); err == nil {
		t.Fatal("OpenDirectRead(missing) expected error")
	}
	failListen := DirectTransport{
		Listen: func(context.Context, string) (net.Listener, error) { return nil, errors.New("bind failed") },
	}
	if _, err := failListen.OpenDirectRead(t.Context(), srcPath, 0, "tok", 200); !errors.Is(err, ErrDirectUnavailable) {
		t.Fatalf("OpenDirectRead(listen fail) = %v, want ErrDirectUnavailable", err)
	}
	badAddr := newPipeListener("not-a-hostport")
	closeQuiet(t, badAddr)
	if _, err := (DirectTransport{Listen: func(context.Context, string) (net.Listener, error) { return badAddr, nil }}).OpenDirectRead(t.Context(), srcPath, 0, "tok", 5); !errors.Is(err, ErrDirectUnavailable) {
		t.Fatalf("OpenDirectRead(bad addr) = %v, want ErrDirectUnavailable", err)
	}
}

// Pipeline: Receiver pulls file directly over TLS 1.3 with token check, progress, resume, and SHA-256 verification
func TestPipelineReceiverPullsFileDirectlyOverTLS13WithResumeAndProgress(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.bin")
	dstPath := filepath.Join(dir, "dst.bin")
	payload := bytes.Repeat([]byte("0123456789abcdef"), 310_000) // ~4.96 MiB (> 4 MiB remaining after 700 KiB resume)
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])
	if err := os.WriteFile(srcPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	// Pre-seed a resumable partial file with the first 700 KiB.
	const resumeOffset = 700 << 10
	if err := os.WriteFile(partialFilePath(dstPath), payload[:resumeOffset], 0o600); err != nil {
		t.Fatal(err)
	}

	ln := newPipeListener("127.0.0.1:45124")
	closeQuiet(t, ln)
	token := strings.Repeat("b", 64)
	srcTr := DirectTransport{
		Listen:         func(context.Context, string) (net.Listener, error) { return ln, nil },
		InterfaceAddrs: func() ([]net.Addr, error) { return nil, nil },
	}
	sess, err := srcTr.OpenDirectRead(t.Context(), srcPath, resumeOffset, token, 15)
	if err != nil {
		t.Fatalf("OpenDirectRead() error = %v", err)
	}

	var progressCalls int
	dstTr := DirectTransport{
		Dial: func(ctx context.Context, addr string, cfg *tls.Config) (net.Conn, error) {
			if addr == "dead:1" {
				return nil, errors.New("unreachable")
			}
			return ln.dial(ctx, addr, cfg)
		},
	}
	addrs := append([]string{"dead:1"}, sess.Addresses...)
	final, err := dstTr.PullDirect(t.Context(), addrs, sess.TLSPin, token, dstPath, sess.Mode, false, resumeOffset, 0, func(p DirectProgress) error {
		progressCalls++
		if p.TotalSize != int64(len(payload)) || p.BytesWritten <= resumeOffset {
			t.Errorf("unexpected progress: %+v", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("PullDirect() error = %v", err)
	}
	if !final.Done || final.BytesWritten != int64(len(payload)) || final.SHA256 != wantHash || progressCalls == 0 {
		t.Fatalf("PullDirect() = %+v, progressCalls=%d, want bytes=%d sha=%s", final, progressCalls, len(payload), wantHash)
	}
	got, err := os.ReadFile(dstPath) //nolint:gosec // G304: reading test output inside t.TempDir.
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("committed file mismatch (err=%v, len=%d)", err, len(got))
	}
	if _, err := os.Stat(partialFilePath(dstPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".duqpart should be removed after commit, stat err=%v", err)
	}
	// Also test hex-formatted pin parsing with sha256: prefix and 0-byte file transfer.
	emptySrc := filepath.Join(dir, "empty.bin")
	emptyDst := filepath.Join(dir, "empty-out.bin")
	if err := os.WriteFile(emptySrc, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ln2 := newPipeListener("127.0.0.1:45125")
	closeQuiet(t, ln2)
	src2 := DirectTransport{
		Listen:         func(context.Context, string) (net.Listener, error) { return ln2, nil },
		InterfaceAddrs: func() ([]net.Addr, error) { return nil, nil },
	}
	sess2, err := src2.OpenDirectRead(t.Context(), emptySrc, 0, token, 10)
	if err != nil {
		t.Fatal(err)
	}
	pinBytes, err := base64.StdEncoding.DecodeString(sess2.TLSPin)
	if err != nil {
		t.Fatal(err)
	}
	hexPin := "sha256:" + hex.EncodeToString(pinBytes)
	dst2 := DirectTransport{Dial: ln2.dial}
	res2, err := dst2.PullDirect(t.Context(), sess2.Addresses, hexPin, token, emptyDst, 0o600, true, 0, 15000, nil)
	if err != nil || res2.BytesWritten != 0 || !res2.Done {
		t.Fatalf("PullDirect(empty, hexPin) = %+v, %v", res2, err)
	}
}

// Pipeline: Receiver rejects invalid SPKI pin, wrong token, and digest mismatch
func TestPipelineReceiverRejectsInvalidPinTokenAndDigestMismatch(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "secret.bin")
	dstPath := filepath.Join(dir, "out.bin")
	if err := os.WriteFile(srcPath, []byte("verified content"), 0o600); err != nil {
		t.Fatal(err)
	}
	goodToken := strings.Repeat("c", 64)

	// Invalid SPKI pin fails before sending token.
	ln1 := newPipeListener("127.0.0.1:45126")
	closeQuiet(t, ln1)
	src1 := DirectTransport{Listen: func(context.Context, string) (net.Listener, error) { return ln1, nil }}
	if _, err := src1.OpenDirectRead(t.Context(), srcPath, 0, goodToken, 10); err != nil {
		t.Fatal(err)
	}
	badPin := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, sha256.Size))
	if _, err := (DirectTransport{Dial: ln1.dial}).PullDirect(t.Context(), []string{"127.0.0.1:45126"}, badPin, goodToken, dstPath, 0o600, true, 0, 500, nil); !errors.Is(err, ErrDirectUnavailable) {
		t.Fatalf("PullDirect(bad pin) = %v, want ErrDirectUnavailable", err)
	}

	// Wrong token is rejected by server with Unavailable.
	ln2 := newPipeListener("127.0.0.1:45127")
	closeQuiet(t, ln2)
	src2 := DirectTransport{Listen: func(context.Context, string) (net.Listener, error) { return ln2, nil }}
	sess2, err := src2.OpenDirectRead(t.Context(), srcPath, 0, goodToken, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (DirectTransport{Dial: ln2.dial}).PullDirect(t.Context(), sess2.Addresses, sess2.TLSPin, strings.Repeat("x", 64), dstPath, 0o600, true, 0, 500, nil); !errors.Is(err, ErrDirectUnavailable) {
		t.Fatalf("PullDirect(wrong token) = %v, want ErrDirectUnavailable", err)
	}

	// Corrupted trailer digest triggers ErrDirectDigestMismatch and removes .duqpart.
	srvEnd, cliEnd := memPipe()
	go func() {
		defer func() {
			if cErr := srvEnd.Close(); cErr != nil {
				t.Errorf("srvEnd.Close: %v", cErr)
			}
		}()
		if _, wErr := srvEnd.Write([]byte{0, 0, 0, 4, 't', 'e', 's', 't'}); wErr != nil {
			t.Errorf("write chunk: %v", wErr)
		}
		var badTrailer [4 + sha256.Size]byte
		badTrailer[4] = 0xff
		if _, wErr := srvEnd.Write(badTrailer[:]); wErr != nil {
			t.Errorf("write trailer: %v", wErr)
		}
	}()
	w, err := (LocalFiles{}).OpenWrite(dstPath, 0o600, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := finishDirectPull(cliEnd, w, 4, 0, nil); !errors.Is(err, ErrDirectDigestMismatch) {
		t.Fatalf("finishDirectPull(bad digest) = %v, want ErrDirectDigestMismatch", err)
	}
	if err := cliEnd.Close(); err != nil {
		t.Fatalf("cliEnd.Close: %v", err)
	}
	if _, err := os.Stat(partialFilePath(dstPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".duqpart should be removed after digest mismatch, stat err=%v", err)
	}
	if _, err := os.Stat(dstPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target file must not exist after digest mismatch, stat err=%v", err)
	}

	// Malformed pin and empty pull args return errors cleanly.
	if _, err := (DirectTransport{}).PullDirect(t.Context(), []string{"127.0.0.1:1"}, "not-base64!", goodToken, dstPath, 0o600, true, 0, 100, nil); !errors.Is(err, ErrDirectUnavailable) {
		t.Fatalf("PullDirect(malformed pin) = %v, want ErrDirectUnavailable", err)
	}
	if _, err := (DirectTransport{}).PullDirect(t.Context(), nil, badPin, goodToken, dstPath, 0o600, true, 0, 100, nil); err == nil {
		t.Fatal("PullDirect(empty addrs) expected error")
	}
	// Verify helper guards on mid-stream EOF and oversized frame.
	srvBad, cliBad := memPipe()
	go func() {
		defer func() {
			if cErr := srvBad.Close(); cErr != nil {
				t.Errorf("srvBad.Close: %v", cErr)
			}
		}()
		if _, wErr := srvBad.Write([]byte{0x01, 0x00, 0x00, 0x00}); wErr != nil {
			t.Errorf("write oversized: %v", wErr)
		}
	}()
	w2, err := (LocalFiles{}).OpenWrite(dstPath, 0o600, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := finishDirectPull(cliBad, w2, 10, 0, nil); !errors.Is(err, ErrDirectUnavailable) {
		t.Fatalf("finishDirectPull(oversized frame) = %v, want ErrDirectUnavailable", err)
	}
	if err := cliBad.Close(); err != nil {
		t.Fatalf("cliBad.Close: %v", err)
	}
	if _, err := os.Stat(partialFilePath(dstPath)); err != nil {
		t.Fatalf(".duqpart should be paused and kept after transient failure, stat err=%v", err)
	}
}
