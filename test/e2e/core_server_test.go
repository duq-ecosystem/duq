package e2e

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"sync"
	"syscall"
	"testing"
)

// closedPort returns a local port that nothing listens on.
func closedPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// startCore starts the core with env and returns it with the addr of its listening line.
func startCore(t *testing.T, env []string) (*proc, string) {
	t.Helper()
	core := start(t, binary(t, "duq"), env)
	addr, ok := core.waitFor("listening")["addr"].(string)
	if !ok {
		t.Fatal("listening line has no string addr")
	}
	return core, addr
}

type response struct {
	status int
	header http.Header
	body   map[string]any
}

// get requests url with the given request headers and decodes the JSON body.
func get(t *testing.T, url string, header map[string]string) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", data, err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: body}
}

func assertResponse(t *testing.T, got response, status int, body map[string]any) {
	t.Helper()
	if got.status != status {
		t.Errorf("status %d, want %d", got.status, status)
	}
	if !reflect.DeepEqual(got.body, body) {
		t.Errorf("body %v, want %v", got.body, body)
	}
}

// startCoreThenLosePostgres starts the core against its database through a TCP relay, waits for the listening line,
// and then closes the relay with every connection through it: Postgres is unreachable from then on. The core
// migrates its database at start, so it cannot start without one.
func startCoreThenLosePostgres(t *testing.T) (*proc, string) {
	t.Helper()
	env := coreEnv(t)
	dsn, err := url.Parse(envValue(t, env, "DUQ_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	relay := newRelay(t, dsn.Host)
	dsn.Host = relay.addr()
	core, addr := startCore(t, withEnv(env, "DUQ_POSTGRES_DSN", ptr(dsn.String())))
	relay.close()
	return core, addr
}

// relay forwards the TCP connections it accepts to target until it is closed.
type relay struct {
	t        *testing.T
	listener net.Listener
	copies   sync.WaitGroup
	mu       sync.Mutex
	conns    []net.Conn
	errs     []error
}

func newRelay(t *testing.T, target string) *relay {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &relay{t: t, listener: l}
	r.copies.Go(func() { r.serve(target) })
	return r
}

func (r *relay) addr() string { return r.listener.Addr().String() }

func (r *relay) serve(target string) {
	for {
		in, err := r.listener.Accept()
		if err != nil {
			r.record(err)
			return
		}
		out, err := net.Dial("tcp", target)
		if err != nil {
			r.record(errors.Join(err, in.Close()))
			return
		}
		r.mu.Lock()
		r.conns = append(r.conns, in, out)
		r.mu.Unlock()
		r.copies.Go(func() { r.copy(out, in) })
		r.copies.Go(func() { r.copy(in, out) })
	}
}

// copy copies until either side ends and then closes both.
func (r *relay) copy(dst, src net.Conn) {
	_, err := io.Copy(dst, src)
	r.record(errors.Join(err, dst.Close(), src.Close()))
}

// record keeps an error that is not the end of a connection the relay closed itself.
func (r *relay) record(err error) {
	if err == nil || errors.Is(err, net.ErrClosed) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, err)
}

// close stops accepting, closes every relayed connection, and waits until the relay has stopped.
func (r *relay) close() {
	if err := r.listener.Close(); err != nil {
		r.t.Fatal(err)
	}
	r.mu.Lock()
	for _, c := range r.conns {
		r.record(c.Close())
	}
	r.mu.Unlock()
	r.copies.Wait()
	for _, err := range r.errs {
		r.t.Error(err)
	}
}

func TestCoreWritesTheListeningLine(t *testing.T) {
	_, addr := startCore(t, coreEnv(t))
	if !regexp.MustCompile(`^127\.0\.0\.1:[1-9][0-9]*$`).MatchString(addr) {
		t.Fatalf("addr %q is not 127.0.0.1:<port>", addr)
	}
	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestHealthWithBothDependenciesReachable(t *testing.T) {
	_, addr := startCore(t, coreEnv(t))
	got := get(t, "http://"+addr+"/health", nil)
	assertResponse(t, got, http.StatusOK, map[string]any{"version": revision, "postgres": true, "nats": true})
	if ct := got.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q, want application/json", ct)
	}
}

func TestHealthWithPostgresUnreachable(t *testing.T) {
	_, addr := startCoreThenLosePostgres(t)
	got := get(t, "http://"+addr+"/health", nil)
	assertResponse(t, got, http.StatusServiceUnavailable,
		map[string]any{"version": revision, "postgres": false, "nats": true})
}

func TestHealthWithTheBusUnreachable(t *testing.T) {
	_, addr := startCore(t, withEnv(coreEnv(t), "DUQ_NATS_URL", ptr("nats://127.0.0.1:"+closedPort(t))))
	got := get(t, "http://"+addr+"/health", nil)
	assertResponse(t, got, http.StatusServiceUnavailable,
		map[string]any{"version": revision, "postgres": true, "nats": false})
}

func TestRequestIdentifierIsReturnedAndLogged(t *testing.T) {
	core, addr := startCore(t, coreEnv(t))
	got := get(t, "http://"+addr+"/nodes/ghost", map[string]string{"X-Request-Id": "client-value"})
	id := got.header.Get("X-Request-Id")
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Fatalf("X-Request-Id %q does not match ^[0-9a-f]{32}$", id)
	}
	assertLine(t, core.waitFor("http request"),
		map[string]any{"request_id": id, "method": "GET", "path": "/nodes/ghost", "status": float64(got.status)})
}

func TestHealthyHealthRequestIsNotLogged(t *testing.T) {
	core, addr := startCore(t, coreEnv(t))
	if got := get(t, "http://"+addr+"/health", nil); got.status != http.StatusOK {
		t.Fatalf("GET /health status %d, want 200", got.status)
	}
	get(t, "http://"+addr+"/nodes/ghost", nil)
	assertLine(t, core.waitFor("http request"), map[string]any{"path": "/nodes/ghost"})
}

func TestFailedHealthRequestIsLogged(t *testing.T) {
	core, addr := startCoreThenLosePostgres(t)
	get(t, "http://"+addr+"/health", nil)
	assertLine(t, core.waitFor("http request"),
		map[string]any{"path": "/health", "status": float64(http.StatusServiceUnavailable)})
}

// assertLine checks that the log line has every field of want with its value.
func assertLine(t *testing.T, line, want map[string]any) {
	t.Helper()
	for k, v := range want {
		if line[k] != v {
			t.Errorf("%s line field %s = %v, want %v", line["msg"], k, line[k], v)
		}
	}
}

func TestCoreStopsOnSIGTERM(t *testing.T) {
	core, _ := startCore(t, coreEnv(t))
	if err := core.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if _, code := core.exit(); code != 0 {
		t.Fatalf("exit code %d, want 0; stderr: %s", code, core.stderr)
	}
}
