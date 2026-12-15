package e2e

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"reflect"
	"regexp"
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

func closedPostgresDSN(t *testing.T) string {
	return "postgres://postgres:postgres@127.0.0.1:" + closedPort(t) + "/postgres?sslmode=disable"
}

func TestCoreWritesTheListeningLine(t *testing.T) {
	_, addr := startCore(t, coreEnv())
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
	_, addr := startCore(t, coreEnv())
	got := get(t, "http://"+addr+"/health", nil)
	assertResponse(t, got, http.StatusOK, map[string]any{"version": revision, "postgres": true, "nats": true})
	if ct := got.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q, want application/json", ct)
	}
}

func TestHealthWithPostgresUnreachable(t *testing.T) {
	_, addr := startCore(t, withEnv(coreEnv(), "DUQ_POSTGRES_DSN", ptr(closedPostgresDSN(t))))
	got := get(t, "http://"+addr+"/health", nil)
	assertResponse(t, got, http.StatusServiceUnavailable,
		map[string]any{"version": revision, "postgres": false, "nats": true})
}

func TestHealthWithTheBusUnreachable(t *testing.T) {
	_, addr := startCore(t, withEnv(coreEnv(), "DUQ_NATS_URL", ptr("nats://127.0.0.1:"+closedPort(t))))
	got := get(t, "http://"+addr+"/health", nil)
	assertResponse(t, got, http.StatusServiceUnavailable,
		map[string]any{"version": revision, "postgres": true, "nats": false})
}

func TestRequestIdentifierIsReturnedAndLogged(t *testing.T) {
	core, addr := startCore(t, coreEnv())
	got := get(t, "http://"+addr+"/health", map[string]string{"X-Request-Id": "client-value"})
	id := got.header.Get("X-Request-Id")
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Fatalf("X-Request-Id %q does not match ^[0-9a-f]{32}$", id)
	}
	line := core.waitFor("http request")
	want := map[string]any{"request_id": id, "method": "GET", "path": "/health", "status": float64(got.status)}
	for k, v := range want {
		if line[k] != v {
			t.Errorf("http request line field %s = %v, want %v", k, line[k], v)
		}
	}
}

func TestCoreStopsOnSIGTERM(t *testing.T) {
	core, _ := startCore(t, coreEnv())
	if err := core.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if _, code := core.exit(); code != 0 {
		t.Fatalf("exit code %d, want 0; stderr: %s", code, core.stderr)
	}
}
