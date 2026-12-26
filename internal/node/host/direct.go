package host

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"math/big"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	directChunkSize        = 1 << 20
	directProgressBytes    = 4 << 20
	directProgressInterval = 500 * time.Millisecond
	defaultDirectTTL       = 30 * time.Second
	maxDirectTTL           = 120 * time.Second
	defaultDialTimeout     = 1500 * time.Millisecond
	maxDialTimeout         = 10 * time.Second
	directAuthTimeout      = 10 * time.Second
	directIOTimeout        = 30 * time.Second
	directMaxTokenLen      = 1024
	directStatusOK         = byte(0x00)
	directStatusErr        = byte(0x01)
)

// ErrDirectUnavailable reports that a direct LAN connection could not be established or authenticated before data flowed.
var ErrDirectUnavailable = errors.New("direct LAN transfer unavailable")

// ErrDirectDigestMismatch reports that the received file's full SHA-256 did not match the sender trailer.
var ErrDirectDigestMismatch = errors.New("direct LAN sha256 mismatch")

// ErrDirectOutOfRange reports that the requested read offset exceeds the source file size.
var ErrDirectOutOfRange = errors.New("direct LAN offset exceeds file size")

// DirectWriter mirrors AtomicFileWriter for streaming resumable direct writes and test doubles.
type DirectWriter interface {
	io.Writer
	HashPrefix(dst io.Writer) (int64, error)
	Commit() error
	Pause() error
	Abort() error
}

// DirectFiles abstracts local file access used by DirectTransport.
type DirectFiles interface {
	OpenRead(path string) (io.ReadCloser, int64, uint32, error)
	OpenWrite(path string, mode uint32, overwrite bool, offset int64) (DirectWriter, error)
}

type localDirectFiles struct{}

func (localDirectFiles) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	return LocalFiles{}.OpenRead(path)
}

func (localDirectFiles) OpenWrite(path string, mode uint32, overwrite bool, offset int64) (DirectWriter, error) {
	return LocalFiles{}.OpenWrite(path, mode, overwrite, offset)
}

// DirectSession describes an active one-shot TLS 1.3 LAN listener for a single read request.
type DirectSession struct {
	Addresses []string
	TLSPin    string
	TotalSize int64
	Mode      uint32
}

// DirectProgress reports incremental or completed byte count for a direct LAN pull transfer.
type DirectProgress struct {
	BytesWritten int64
	TotalSize    int64
	Done         bool
	SHA256       string
}

// DirectTransport serves and pulls direct ephemeral TLS 1.3 LAN file transfers.
type DirectTransport struct {
	Files          DirectFiles
	Listen         func(ctx context.Context, addr string) (net.Listener, error)
	Dial           func(ctx context.Context, addr string, cfg *tls.Config) (net.Conn, error)
	InterfaceAddrs func() ([]net.Addr, error)
}

func (t DirectTransport) files() DirectFiles {
	if t.Files != nil {
		return t.Files
	}
	return localDirectFiles{}
}

func (t DirectTransport) listenFn() func(context.Context, string) (net.Listener, error) {
	if t.Listen != nil {
		return t.Listen
	}
	return listenDirectTCP
}

func (t DirectTransport) dialFn() func(context.Context, string, *tls.Config) (net.Conn, error) {
	if t.Dial != nil {
		return t.Dial
	}
	return dialDirectTLS
}

func (t DirectTransport) addrsFn() func() ([]net.Addr, error) {
	if t.InterfaceAddrs != nil {
		return t.InterfaceAddrs
	}
	return net.InterfaceAddrs
}

// OpenDirectRead validates path and offset, binds an ephemeral one-shot TLS 1.3 listener, and returns candidate addresses and pin.
func (t DirectTransport) OpenDirectRead(ctx context.Context, path string, offset int64, token string, ttlSeconds int32) (DirectSession, error) {
	if path == "" || token == "" || len(token) > directMaxTokenLen || offset < 0 {
		return DirectSession{}, errors.New("invalid direct read request")
	}
	r, size, mode, err := t.files().OpenRead(path)
	if err != nil {
		return DirectSession{}, err
	}
	if offset > size {
		_ = r.Close() //nolint:errcheck // best-effort close on invalid offset.
		return DirectSession{}, fmt.Errorf("%w: %d > %d", ErrDirectOutOfRange, offset, size)
	}
	cert, pin, err := generateEphemeralCert()
	if err != nil {
		_ = r.Close() //nolint:errcheck // best-effort close after cert failure.
		return DirectSession{}, err
	}
	ln, err := t.listenFn()(ctx, ":0")
	if err != nil {
		_ = r.Close() //nolint:errcheck // best-effort close after listen failure.
		return DirectSession{}, fmt.Errorf("%w: listen: %w", ErrDirectUnavailable, err)
	}
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		_ = errors.Join(ln.Close(), r.Close()) //nolint:errcheck // best-effort cleanup.
		return DirectSession{}, fmt.Errorf("%w: listener address: %w", ErrDirectUnavailable, err)
	}
	go serveDirectOnce(ln, directServerTLSConfig(cert), r, size, offset, token, clampDirectTTL(ttlSeconds))
	return DirectSession{
		Addresses: directCandidates(port, t.addrsFn()),
		TLSPin:    pin,
		TotalSize: size,
		Mode:      mode,
	}, nil
}

// PullDirect dials candidate peer addresses over TLS 1.3 with SPKI pinning, streams the file into .duqpart, and commits on SHA-256 match.
func (t DirectTransport) PullDirect(
	ctx context.Context,
	addresses []string,
	tlsPin, token, destPath string,
	mode uint32,
	overwrite bool,
	offset int64,
	dialTimeoutMs int32,
	onProgress func(DirectProgress) error,
) (DirectProgress, error) {
	if len(addresses) == 0 || tlsPin == "" || token == "" || len(token) > directMaxTokenLen || destPath == "" || offset < 0 {
		return DirectProgress{}, errors.New("invalid direct pull request")
	}
	cliCfg, err := directClientTLSConfig(tlsPin)
	if err != nil {
		return DirectProgress{}, fmt.Errorf("%w: %w", ErrDirectUnavailable, err)
	}
	conn, err := dialFirstDirect(ctx, addresses, cliCfg, clampDialTimeout(dialTimeoutMs), t.dialFn())
	if err != nil {
		return DirectProgress{}, err
	}
	defer func() { _ = conn.Close() }() //nolint:errcheck // best-effort close after pull completes.
	totalSize, err := handshakeDirectClient(conn, token)
	if err != nil {
		return DirectProgress{}, err
	}
	w, err := t.files().OpenWrite(destPath, mode, overwrite, offset)
	if err != nil {
		return DirectProgress{}, err
	}
	return finishDirectPull(conn, w, totalSize, offset, onProgress)
}

func finishDirectPull(conn net.Conn, w DirectWriter, totalSize, offset int64, onProgress func(DirectProgress) error) (DirectProgress, error) {
	written, digest, err := receiveDirectStream(conn, w, totalSize, offset, onProgress)
	if err != nil {
		if errors.Is(err, ErrDirectDigestMismatch) {
			_ = w.Abort() //nolint:errcheck // best-effort cleanup on digest mismatch.
		} else {
			_ = w.Pause() //nolint:errcheck // preserve partial bytes for resume.
		}
		return DirectProgress{}, err
	}
	if err := w.Commit(); err != nil {
		return DirectProgress{}, err
	}
	return DirectProgress{BytesWritten: written, TotalSize: totalSize, Done: true, SHA256: digest}, nil
}

func clampDirectTTL(seconds int32) time.Duration {
	if seconds <= 0 {
		return defaultDirectTTL
	}
	d := time.Duration(seconds) * time.Second
	if d > maxDirectTTL {
		return maxDirectTTL
	}
	return d
}

func clampDialTimeout(ms int32) time.Duration {
	if ms <= 0 {
		return defaultDialTimeout
	}
	d := time.Duration(ms) * time.Millisecond
	if d > maxDialTimeout {
		return maxDialTimeout
	}
	return d
}

func serveDirectOnce(ln net.Listener, srvCfg *tls.Config, r io.ReadCloser, size, offset int64, token string, ttl time.Duration) {
	defer func() { _ = r.Close() }() //nolint:errcheck // best-effort close when single-use listener ends.
	if dl, ok := ln.(interface{ SetDeadline(time.Time) error }); ok {
		_ = dl.SetDeadline(time.Now().Add(ttl)) //nolint:errcheck // best-effort accept deadline.
	}
	raw, err := ln.Accept()
	_ = ln.Close() //nolint:errcheck // one-shot listener closes immediately after first accept or error.
	if err != nil {
		return
	}
	conn := tls.Server(raw, srvCfg)
	defer func() { _ = conn.Close() }() //nolint:errcheck // best-effort close after streaming finishes.
	serveDirectConn(conn, r, size, offset, token)
}

func serveDirectConn(conn net.Conn, r io.Reader, size, offset int64, token string) {
	_ = conn.SetDeadline(time.Now().Add(directAuthTimeout)) //nolint:errcheck // best-effort auth timeout.
	got, err := readDirectToken(conn)
	if err != nil || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
		_, _ = conn.Write([]byte{directStatusErr}) //nolint:errcheck // best-effort rejection byte.
		return
	}
	if size < 0 {
		_, _ = conn.Write([]byte{directStatusErr}) //nolint:errcheck // best-effort rejection byte.
		return
	}
	if err := writeDirectHeader(conn, uint64(size)); err != nil {
		return
	}
	hasher := sha256.New()
	if offset > 0 {
		if _, err := io.CopyN(hasher, r, offset); err != nil {
			return
		}
	}
	writeDirectFrames(conn, r, hasher)
}

func readDirectToken(r io.Reader) (string, error) {
	var lenBuf [2]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return "", err
	}
	n := int(binary.BigEndian.Uint16(lenBuf[:]))
	if n == 0 || n > directMaxTokenLen {
		return "", errors.New("invalid direct token length")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func writeDirectHeader(w io.Writer, totalSize uint64) error {
	var hdr [9]byte
	hdr[0] = directStatusOK
	binary.BigEndian.PutUint64(hdr[1:], totalSize)
	_, err := w.Write(hdr[:])
	return err
}

func writeDirectFrames(conn net.Conn, r io.Reader, hasher hash.Hash) {
	buf := make([]byte, directChunkSize)
	var frameLen [4]byte
	for {
		n, readErr := r.Read(buf)
		if n > 0 && n <= directChunkSize {
			_, _ = hasher.Write(buf[:n])
			binary.BigEndian.PutUint32(frameLen[:], uint32(n))
			_ = conn.SetWriteDeadline(time.Now().Add(directIOTimeout)) //nolint:errcheck // best-effort idle write deadline.
			if _, err := conn.Write(frameLen[:]); err != nil {
				return
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				return
			}
		}
		if errors.Is(readErr, io.EOF) {
			writeDirectTrailer(conn, hasher)
			return
		}
		if readErr != nil {
			return
		}
	}
}

func writeDirectTrailer(conn net.Conn, hasher hash.Hash) {
	var end [4 + sha256.Size]byte
	copy(end[4:], hasher.Sum(nil))
	_ = conn.SetWriteDeadline(time.Now().Add(directIOTimeout)) //nolint:errcheck // best-effort trailer write deadline.
	_, _ = conn.Write(end[:])                                  //nolint:errcheck // peer will detect truncated stream on failure.
}

type dialAttempt struct {
	conn net.Conn
	err  error
}

func dialFirstDirect(ctx context.Context, addresses []string, cfg *tls.Config, timeout time.Duration, dial func(context.Context, string, *tls.Config) (net.Conn, error)) (net.Conn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	results := make(chan dialAttempt, len(addresses))
	var wg sync.WaitGroup
	for _, addr := range addresses {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			conn, err := dial(dialCtx, target, cfg.Clone())
			results <- dialAttempt{conn: conn, err: err}
		}(addr)
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	var (
		winner  net.Conn
		lastErr error
	)
	for res := range results {
		if res.conn != nil {
			if winner == nil {
				winner = res.conn
				cancel()
				continue
			}
			_ = res.conn.Close() //nolint:errcheck // close losing parallel dial attempt.
			continue
		}
		if res.err != nil && lastErr == nil {
			lastErr = res.err
		}
	}
	if winner != nil {
		return winner, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no reachable candidate addresses")
	}
	return nil, fmt.Errorf("%w: %w", ErrDirectUnavailable, lastErr)
}

func handshakeDirectClient(conn net.Conn, token string) (int64, error) {
	_ = conn.SetDeadline(time.Now().Add(directAuthTimeout)) //nolint:errcheck // best-effort auth timeout.
	req := make([]byte, 2+len(token))
	binary.BigEndian.PutUint16(req[:2], uint16(len(token))) //nolint:gosec // G115: len(token) bounded by directMaxTokenLen.
	copy(req[2:], token)
	if _, err := conn.Write(req); err != nil {
		return 0, fmt.Errorf("%w: send token: %w", ErrDirectUnavailable, err)
	}
	var statusBuf [1]byte
	if _, err := io.ReadFull(conn, statusBuf[:]); err != nil {
		return 0, fmt.Errorf("%w: read status: %w", ErrDirectUnavailable, err)
	}
	if statusBuf[0] != directStatusOK {
		return 0, fmt.Errorf("%w: rejected by peer", ErrDirectUnavailable)
	}
	var sizeBuf [8]byte
	if _, err := io.ReadFull(conn, sizeBuf[:]); err != nil {
		return 0, fmt.Errorf("%w: read size: %w", ErrDirectUnavailable, err)
	}
	total := binary.BigEndian.Uint64(sizeBuf[:])
	if total > math.MaxInt64 {
		return 0, fmt.Errorf("%w: file size exceeds int64", ErrDirectUnavailable)
	}
	return int64(total), nil
}

func receiveDirectStream(conn net.Conn, w DirectWriter, totalSize, offset int64, onProgress func(DirectProgress) error) (int64, string, error) {
	hasher := sha256.New()
	var written int64
	if offset > 0 {
		n, err := w.HashPrefix(hasher)
		if err != nil {
			return 0, "", fmt.Errorf("hash existing prefix: %w", err)
		}
		written = n
	}
	buf := make([]byte, directChunkSize)
	var frameLenBuf [4]byte
	lastBytes := written
	lastEmit := time.Now()
	for {
		_ = conn.SetReadDeadline(time.Now().Add(directIOTimeout)) //nolint:errcheck // best-effort idle read deadline.
		if _, err := io.ReadFull(conn, frameLenBuf[:]); err != nil {
			return written, "", fmt.Errorf("%w: read frame length: %w", ErrDirectUnavailable, err)
		}
		frameLen := binary.BigEndian.Uint32(frameLenBuf[:])
		if frameLen == 0 {
			return verifyDirectTrailer(conn, hasher.Sum(nil), written)
		}
		if frameLen > directChunkSize {
			return written, "", fmt.Errorf("%w: frame size %d exceeds limit", ErrDirectUnavailable, frameLen)
		}
		chunk := buf[:frameLen]
		if _, err := io.ReadFull(conn, chunk); err != nil {
			return written, "", fmt.Errorf("%w: read frame payload: %w", ErrDirectUnavailable, err)
		}
		n, err := w.Write(chunk)
		if err != nil {
			return written, "", err
		}
		_, _ = hasher.Write(chunk[:n])
		written += int64(n)
		lastBytes, lastEmit, err = maybeEmitProgress(onProgress, written, totalSize, lastBytes, lastEmit)
		if err != nil {
			return written, "", err
		}
	}
}

func maybeEmitProgress(onProgress func(DirectProgress) error, written, totalSize, lastBytes int64, lastEmit time.Time) (int64, time.Time, error) {
	if onProgress == nil {
		return lastBytes, lastEmit, nil
	}
	if written-lastBytes < directProgressBytes && time.Since(lastEmit) < directProgressInterval {
		return lastBytes, lastEmit, nil
	}
	if err := onProgress(DirectProgress{BytesWritten: written, TotalSize: totalSize}); err != nil {
		return lastBytes, lastEmit, err
	}
	return written, time.Now(), nil
}

func verifyDirectTrailer(conn net.Conn, actual []byte, written int64) (int64, string, error) {
	var want [sha256.Size]byte
	if _, err := io.ReadFull(conn, want[:]); err != nil {
		return written, "", fmt.Errorf("%w: read trailer digest: %w", ErrDirectUnavailable, err)
	}
	actualHex := hex.EncodeToString(actual)
	wantHex := hex.EncodeToString(want[:])
	if subtle.ConstantTimeCompare(actual, want[:]) != 1 {
		return written, "", fmt.Errorf("%w: got %s, want %s", ErrDirectDigestMismatch, actualHex, wantHex)
	}
	return written, actualHex, nil
}

func directCandidates(port string, addrsFn func() ([]net.Addr, error)) []string {
	var privateAddrs, otherAddrs []string
	if addrs, err := addrsFn(); err == nil {
		for _, addr := range addrs {
			ip := ipv4FromAddr(addr)
			if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
				continue
			}
			formatted := net.JoinHostPort(ip.String(), port)
			if isPrivateOrCGNAT(ip) {
				privateAddrs = append(privateAddrs, formatted)
			} else {
				otherAddrs = append(otherAddrs, formatted)
			}
		}
	}
	out := make([]string, 0, len(privateAddrs)+len(otherAddrs)+1)
	out = append(out, privateAddrs...)
	out = append(out, otherAddrs...)
	out = append(out, net.JoinHostPort("127.0.0.1", port))
	return out
}

func ipv4FromAddr(addr net.Addr) net.IP {
	switch a := addr.(type) {
	case *net.IPNet:
		return a.IP.To4()
	case *net.IPAddr:
		return a.IP.To4()
	default:
		return nil
	}
}

func isPrivateOrCGNAT(ip net.IP) bool {
	if ip.IsPrivate() {
		return true
	}
	v4 := ip.To4()
	return v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
}

func generateEphemeralCert() (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generate ephemeral EC key: %w", err)
	}
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generate ephemeral serial: %w", err)
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "duq-direct"},
		NotBefore:    now.Add(-time.Minute),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("create ephemeral cert: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("marshal ephemeral EC key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	cert.Leaf = leaf
	sum := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	return cert, base64.StdEncoding.EncodeToString(sum[:]), nil
}

func directServerTLSConfig(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		Certificates:           []tls.Certificate{cert},
		MinVersion:             tls.VersionTLS13,
		SessionTicketsDisabled: true,
	}
}

func directClientTLSConfig(pin string) (*tls.Config, error) {
	want, err := decodeDirectPin(pin)
	if err != nil {
		return nil, err
	}
	return &tls.Config{ // NOSONAR: SPKI pinning in VerifyPeerCertificate replaces CA verification.
		// #nosec G402 -- SPKI pinning in VerifyPeerCertificate replaces CA verification.
		InsecureSkipVerify:     true, // NOSONAR: SPKI pinning in VerifyPeerCertificate replaces CA verification.
		MinVersion:             tls.VersionTLS13,
		SessionTicketsDisabled: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("missing peer certificate")
			}
			leaf, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return err
			}
			got := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
			if subtle.ConstantTimeCompare(got[:], want) != 1 {
				return errors.New("direct TLS SPKI pin mismatch")
			}
			return nil
		},
	}, nil
}

func decodeDirectPin(pin string) ([]byte, error) {
	p := strings.TrimPrefix(strings.TrimSpace(pin), "sha256:")
	if p == "" {
		return nil, errors.New("invalid direct TLS SPKI pin")
	}
	if b, err := base64.StdEncoding.DecodeString(p); err == nil && len(b) == sha256.Size {
		return b, nil
	}
	if b, err := hex.DecodeString(p); err == nil && len(b) == sha256.Size {
		return b, nil
	}
	return nil, errors.New("invalid direct TLS SPKI pin")
}
