package compose

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/test/doubles/telegram"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// exampleEnv returns the KEY=value lines of .env.example, in order.
func exampleEnv(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}

func writeEnvFile(t *testing.T, lines []string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func uniqueProject(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "duqtest" + hex.EncodeToString(b)
}

// run executes a command in the repository root and returns its combined output and its error.
func run(t *testing.T, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestStackRefusesAMissingVariable(t *testing.T) {
	var lines []string
	for _, line := range exampleEnv(t) {
		if !strings.HasPrefix(line, "DUQ_POSTGRES_PASSWORD=") {
			lines = append(lines, line)
		}
	}
	envFile := writeEnvFile(t, lines)
	project := uniqueProject(t)

	out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "up", "-d", "--wait")
	if err == nil {
		t.Fatalf("docker compose up succeeded; output:\n%s", out)
	}
	if !strings.Contains(out, "DUQ_POSTGRES_PASSWORD") {
		t.Fatalf("output does not name DUQ_POSTGRES_PASSWORD:\n%s", out)
	}

	ps, err := run(t, "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project)
	if err != nil {
		t.Fatalf("docker ps: %v\n%s", err, ps)
	}
	if strings.TrimSpace(ps) != "" {
		t.Fatalf("containers of project %s exist: %s", project, ps)
	}
}

// stack is a running stack started by startStack.
type stack struct {
	project string
	envFile string
	env     []string
	httpURL string
	commit  string
	tg      *telegram.Double
}

// value returns the value of key in the stack's environment file.
func (s stack) value(t *testing.T, key string) string {
	t.Helper()
	for _, line := range s.env {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return value
		}
	}
	t.Fatalf("the environment file has no %s", key)
	return ""
}

// compose runs docker compose against the stack's project and environment file.
func (s stack) compose(t *testing.T, args ...string) string {
	t.Helper()
	out, err := run(t, "docker", append([]string{"compose", "--project-name", s.project, "--env-file", s.envFile}, args...)...)
	if err != nil {
		t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func freePort(t *testing.T) string {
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

// bridgeGateway returns the address of the Docker bridge gateway, at which a container reaches the host.
func bridgeGateway(t *testing.T) string {
	t.Helper()
	out, err := run(t, "docker", "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}}{{end}}")
	if err != nil {
		t.Fatalf("docker network inspect bridge: %v\n%s", err, out)
	}
	gateway := strings.TrimSpace(out)
	if net.ParseIP(gateway) == nil {
		t.Fatalf("the bridge network has gateway %q, want an IP address", gateway)
	}
	return gateway
}

// buildImage builds the image of the checkout tagged with its commit hash and returns the image and the hash.
func buildImage(t *testing.T) (image, commit string) {
	t.Helper()
	var repository string
	for _, line := range exampleEnv(t) {
		if value, ok := strings.CutPrefix(line, "DUQ_IMAGE="); ok {
			repository = value[:strings.LastIndex(value, ":")]
		}
	}
	if repository == "" {
		t.Fatal(".env.example has no DUQ_IMAGE")
	}
	out, err := run(t, "git", "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v\n%s", err, out)
	}
	commit = strings.TrimSpace(out)
	image = repository + ":" + commit
	if out, err := run(t, "docker", "build", "--build-arg", "REVISION="+commit, "-t", image, repoRoot(t)); err != nil {
		t.Fatalf("docker build: %v\n%s", err, out)
	}
	return image, commit
}

// startStack builds the image of the checkout tagged with its commit hash, starts a Telegram double on all
// interfaces, and starts the stack from an environment file made from .env.example, on free ports, with the core
// talking to the double. The stack and its volumes are removed at the end of the test.
func startStack(t *testing.T) stack {
	t.Helper()
	image, commit := buildImage(t)
	runtime := filepath.Join(t.TempDir(), "runtime")
	build := exec.Command("go", "build", "-o", runtime, "./test/doubles/antigravity")
	build.Dir = repoRoot(t)
	// The double runs in the core's image, so it needs no C library.
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build of the engine double: %v\n%s", err, out)
	}

	tg := telegram.Start(t, "0.0.0.0:0")
	httpPort, natsPort := freePort(t), freePort(t)
	var env []string
	for _, line := range exampleEnv(t) {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_IMAGE":
			line = key + "=" + image
		case "DUQ_HTTP_PORT":
			line = key + "=" + httpPort
		case "DUQ_NATS_PORT":
			line = key + "=" + natsPort
		case "DUQ_NODE_NATS_URL":
			line = key + "=nats://127.0.0.1:" + natsPort
		case "DUQ_TELEGRAM_API_URL":
			line = key + "=http://" + net.JoinHostPort(bridgeGateway(t), tg.Port())
		case "DUQ_ENGINE_RUNTIME":
			line = key + "=" + runtime
		}
		env = append(env, line)
	}
	s := stack{
		project: uniqueProject(t),
		envFile: writeEnvFile(t, env),
		env:     env,
		httpURL: "http://127.0.0.1:" + httpPort,
		commit:  commit,
		tg:      tg,
	}
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-name", s.project, "--env-file", s.envFile, "down", "-v"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})
	s.compose(t, "up", "-d", "--wait")
	return s
}

// getJSON requests url and returns the status and the decoded JSON object.
func getJSON(t *testing.T, url string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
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
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

// startNode starts the node taken from the image with the variables of the stack's environment file and waits for
// its ready line. At the end of the test the node receives SIGTERM and must exit with code 0.
func startNode(t *testing.T, s stack) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "duq-node")
	s.compose(t, "cp", "duq:/usr/local/bin/duq-node", path)
	cmd := exec.Command(path)
	cmd.Env = s.env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	out := bufio.NewScanner(stdout)
	t.Cleanup(func() {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Error(err)
		}
		for out.Scan() {
			continue
		}
		if err := cmd.Wait(); err != nil {
			t.Errorf("node after SIGTERM: %v; stderr: %s", err, &stderr)
		}
	})
	for out.Scan() {
		var line map[string]any
		if err := json.Unmarshal(out.Bytes(), &line); err != nil {
			t.Fatalf("node output line is not JSON: %q", out.Text())
		}
		if line["msg"] == "ready" {
			return
		}
	}
	t.Fatalf("node output ended before its ready line; stderr: %s", &stderr)
}

func TestStackStartsFromTheExampleConfiguration(t *testing.T) {
	s := startStack(t)
	startNode(t, s)

	status, body := getJSON(t, s.httpURL+"/health")
	if status != http.StatusOK || body["version"] != s.commit {
		t.Errorf("GET /health: status %d body %v, want 200 with version %s", status, body, s.commit)
	}
	nodeName := s.value(t, "DUQ_NODE_NAME")
	status, body = getJSON(t, s.httpURL+"/nodes/"+nodeName)
	if status != http.StatusOK || body["version"] != s.commit {
		t.Errorf("GET /nodes/%s: status %d body %v, want 200 with version %s", nodeName, status, body, s.commit)
	}

	published := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(s.compose(t, "ps", "--format", "json")), "\n") {
		var c struct {
			Service    string
			Publishers []struct {
				URL           string
				PublishedPort int
			}
		}
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatalf("docker compose ps line %q: %v", line, err)
		}
		published[c.Service] = []string{}
		for _, p := range c.Publishers {
			if p.PublishedPort != 0 {
				published[c.Service] = append(published[c.Service], p.URL)
			}
		}
	}
	want := map[string][]string{"duq": {"127.0.0.1"}, "nats": {"127.0.0.1"}, "postgres": {}}
	if !reflect.DeepEqual(published, want) {
		t.Errorf("published host addresses by service %v, want %v", published, want)
	}

	owner, err := strconv.ParseInt(s.value(t, "DUQ_TELEGRAM_OWNER_ID"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(text, want string) {
		t.Helper()
		s.tg.Add(telegram.Text(owner, owner, "private", text))
		if msg := <-s.tg.Sent(); msg.ChatID != owner || msg.Text != want {
			t.Errorf("sent %+v, want %q to the chat %d", msg, want, owner)
		}
	}
	if msg := <-s.tg.Sent(); msg.ChatID != owner || msg.Text != "Duq is installed and ready. Write to me here." {
		t.Errorf("sent %+v, want the greeting to the chat %d", msg, owner)
	}
	if out := s.compose(t, "exec", "-T", "duq", "duq", "login"); !strings.Contains(out, "signed in") {
		t.Errorf("duq login printed %q, want the line %q", out, "signed in")
	}
	ask("hello", "echo: hello")
	ask("!account", "echo: signed in")
	s.compose(t, "down")
	s.compose(t, "up", "-d", "--wait")
	ask("!account", "echo: signed in")
}

func TestStackRefusesAMissingRuntime(t *testing.T) {
	image, _ := buildImage(t)
	var lines []string
	for _, line := range exampleEnv(t) {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_IMAGE":
			line = key + "=" + image
		case "DUQ_HTTP_PORT", "DUQ_NATS_PORT":
			line = key + "=" + freePort(t)
		case "DUQ_ENGINE_RUNTIME":
			line = key + "=" + filepath.Join(t.TempDir(), "missing")
		}
		lines = append(lines, line)
	}
	envFile := writeEnvFile(t, lines)
	project := uniqueProject(t)
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "down", "-v"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "up", "-d", "--wait")
	if err == nil {
		t.Fatalf("docker compose up succeeded; output:\n%s", out)
	}
	ps, err := run(t, "docker", "ps", "-q", "--filter", "label=com.docker.compose.project="+project,
		"--filter", "label=com.docker.compose.service=duq")
	if err != nil {
		t.Fatalf("docker ps: %v\n%s", err, ps)
	}
	if strings.TrimSpace(ps) != "" {
		t.Fatalf("a container of the core is running: %s", ps)
	}
}

func TestContainerLogLimitsAreApplied(t *testing.T) {
	s := startStack(t)
	ids := strings.Fields(s.compose(t, "ps", "-q"))
	if len(ids) != 3 {
		t.Fatalf("stack has %d containers, want 3", len(ids))
	}
	for _, id := range ids {
		out, err := run(t, "docker", "inspect", "--format", "{{json .HostConfig.LogConfig}}", id)
		if err != nil {
			t.Fatalf("docker inspect: %v\n%s", err, out)
		}
		var logConfig struct {
			Type   string
			Config map[string]string
		}
		if err := json.Unmarshal([]byte(out), &logConfig); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"max-size": "10m", "max-file": "5"}
		if logConfig.Type != "json-file" || !reflect.DeepEqual(logConfig.Config, want) {
			t.Errorf("container %s log config %+v, want json-file %v", id, logConfig, want)
		}
	}
}

func TestHealthCheckTimingIsApplied(t *testing.T) {
	s := startStack(t)
	ids := strings.Fields(s.compose(t, "ps", "-q"))
	if len(ids) != 3 {
		t.Fatalf("stack has %d containers, want 3", len(ids))
	}
	type timing struct {
		Interval, StartPeriod, StartInterval, Timeout time.Duration
		Retries                                       int
	}
	want := timing{
		Interval:      30 * time.Second,
		StartPeriod:   60 * time.Second,
		StartInterval: time.Second,
		Timeout:       5 * time.Second,
		Retries:       3,
	}
	for _, id := range ids {
		out, err := run(t, "docker", "inspect", "--format", "{{json .Config.Healthcheck}}", id)
		if err != nil {
			t.Fatalf("docker inspect: %v\n%s", err, out)
		}
		var got timing
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("container %s health check %+v, want %+v", id, got, want)
		}
	}
}
