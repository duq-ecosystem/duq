package compose

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os"
	"path/filepath"
	"strings"
	"testing"

	installcompose "github.com/duq-ecosystem/duq/internal/install/compose"
)

// Pipeline: A copy of a program interrupted while its container is created leaves no container.
// Docker is reached through a proxy of the test that, once the daemon has created the container, interrupts the copy
// and holds back the daemon's answer, so the copy ends while docker create still waits for it.
func TestACopyInterruptedWhileItsContainerIsCreatedLeavesNoContainer(t *testing.T) {
	t.Parallel()
	ctx, interrupt := context.WithCancel(t.Context())
	defer interrupt()
	daemon := dockerDaemon(t)
	created := make(chan string, 1)
	proxy := &httputil.ReverseProxy{Transport: daemon, Rewrite: func(r *httputil.ProxyRequest) {
		r.Out.URL.Scheme, r.Out.URL.Host = "http", "docker"
	}}
	// The path of a Unix socket is bounded by the system, and t.TempDir holds the long name of the test.
	dir, err := os.MkdirTemp("", "copy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	socket := filepath.Join(dir, "docker.sock")
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/containers/create") {
			proxy.ServeHTTP(w, r)
			return
		}
		out := r.Clone(context.WithoutCancel(r.Context()))
		out.RequestURI, out.URL.Scheme, out.URL.Host = "", "http", "docker"
		resp, err := daemon.RoundTrip(out)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				t.Error(err)
			}
		}()
		// The daemon answers 404 for an image it has not: docker pulls it and asks again, so the answer is the client's.
		if resp.StatusCode != http.StatusCreated {
			w.WriteHeader(resp.StatusCode)
			if _, err := io.Copy(w, resp.Body); err != nil {
				t.Error(err)
			}
			return
		}
		var container struct {
			ID string `json:"Id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&container); err != nil || container.ID == "" {
			t.Errorf("the daemon answered docker create with no container: %v", err)
			return
		}
		created <- container.ID
		interrupt()
		<-r.Context().Done()
	}))
	if err := server.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	var environ []string
	for _, line := range os.Environ() {
		if !strings.HasPrefix(line, "DOCKER_HOST=") && !strings.HasPrefix(line, "DOCKER_CONTEXT=") {
			environ = append(environ, line)
		}
	}
	machine := installcompose.Machine{Host: installcompose.Host{
		Dir: t.TempDir(), Environ: append(environ, "DOCKER_HOST=unix://"+socket), Out: io.Discard, Err: io.Discard,
	}}

	err = machine.CopyProgram(ctx, io.Discard, stackImage(t, "postgres"), "duq", filepath.Join(t.TempDir(), "duq"))

	// The copy has ended: its container's identifier was sent before it was interrupted, or never will be.
	var id string
	select {
	case id = <-created:
	default:
		t.Fatalf("the copy ended with %v before the daemon created its container", err)
	}
	t.Cleanup(func() {
		if out, err := run(t, "docker", "container", "rm", "--force", id); err != nil {
			t.Errorf("docker container rm: %v\n%s", err, out)
		}
	})
	if err == nil {
		t.Error("the interrupted copy succeeded; want an error")
	}
	if out, err := run(t, "docker", "container", "inspect", "--format", "{{.Name}}", id); err == nil {
		t.Errorf("the interrupted copy left its container %s", strings.TrimSpace(out))
	}
}

// dockerDaemon returns the transport to the Docker daemon of the current Docker context, which listens on a Unix
// socket.
func dockerDaemon(t *testing.T) *http.Transport {
	t.Helper()
	out, err := run(t, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	if err != nil {
		t.Fatalf("docker context inspect: %v\n%s", err, out)
	}
	socket, ok := strings.CutPrefix(strings.TrimSpace(out), "unix://")
	if !ok {
		t.Fatalf("the Docker daemon listens on %s; want a Unix socket", strings.TrimSpace(out))
	}
	return &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
}
