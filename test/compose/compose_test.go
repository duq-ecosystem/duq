package compose

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

// deployDir returns the directory of compose.yaml.
func deployDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "deploy"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// exampleEnv returns the KEY=value lines of .env.example, in order.
func exampleEnv() []string {
	var lines []string
	for line := range strings.Lines(deploy.EnvExample) {
		if line = strings.TrimSuffix(line, "\n"); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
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

// run executes a command in the directory of compose.yaml and returns its combined output and its error. A cleanup
// runs it after the test's context has ended, so the command does not end with that context.
func run(t *testing.T, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), name, args...) //nolint:gosec // G204: the test's own commands.
	cmd.Dir = deployDir(t)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestStackRefusesAMissingVariable(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	env := exampleEnv()
	lines := make([]string, 0, len(env))
	for _, line := range env {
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

func freePort(t *testing.T) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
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

// builtImage returns the image of the checkout tagged with its commit hash, which the pipeline, or the developer,
// built before the tests with
// docker build --build-arg REVISION=<hash> -t ghcr.io/duq-ecosystem/duq:<hash> .
func builtImage(t *testing.T) string {
	t.Helper()
	var repository string
	for _, line := range exampleEnv() {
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
	commit := strings.TrimSpace(out)
	image := repository + ":" + commit
	if out, err := run(t, "docker", "image", "inspect", image); err != nil {
		t.Fatalf("the image %s is not built: %v\n%s", image, err, out)
	}
	return image
}

func TestStackRefusesAMissingRuntime(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	image := builtImage(t)
	env := exampleEnv()
	lines := make([]string, 0, len(env))
	for _, line := range env {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_IMAGE":
			line = key + "=" + image
		case "DUQ_HTTP_PORT", "DUQ_NODES_PORT", "DUQ_PUBLIC_PORT":
			line = key + "=" + freePort(t)
		case "DUQ_ENGINE_RUNTIME":
			line = key + "=" + filepath.Join(t.TempDir(), "missing")
		case "COMPOSE_PROFILES":
			line = key + "=runtime"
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
		"--filter", "label=com.docker.compose.service=engine")
	if err != nil {
		t.Fatalf("docker ps: %v\n%s", err, ps)
	}
	if strings.TrimSpace(ps) != "" {
		t.Fatalf("a container of the service engine is running: %s", ps)
	}
}

// stackEnv returns an environment file of .env.example for image, on free ports, with a runtime that exists and the
// Compose profiles profiles.
func stackEnv(t *testing.T, image, profiles string) string {
	t.Helper()
	runtime := filepath.Join(t.TempDir(), "runtime")
	if err := os.WriteFile(runtime, nil, 0o755); err != nil { //nolint:gosec // G306: the runtime's executable is executable.
		t.Fatal(err)
	}
	env := exampleEnv()
	lines := make([]string, 0, len(env))
	for _, line := range env {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_IMAGE":
			line = key + "=" + image
		case "DUQ_HTTP_PORT", "DUQ_NODES_PORT", "DUQ_PUBLIC_PORT":
			line = key + "=" + freePort(t)
		case "DUQ_ENGINE_RUNTIME":
			line = key + "=" + runtime
		case "COMPOSE_PROFILES":
			line = key + "=" + profiles
		}
		lines = append(lines, line)
	}
	return writeEnvFile(t, lines)
}

func TestWithoutTheProfileNoContainerOfTheEngineExists(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	envFile := stackEnv(t, builtImage(t), "")
	project := uniqueProject(t)
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "down", "-v"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	if out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "create"); err != nil {
		t.Fatalf("docker compose create: %v\n%s", err, out)
	}

	ps, err := run(t, "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project,
		"--filter", "label=com.docker.compose.service=engine")
	if err != nil {
		t.Fatalf("docker ps: %v\n%s", err, ps)
	}
	if strings.TrimSpace(ps) != "" {
		t.Errorf("a container of the service engine exists: %s", ps)
	}
	core, err := run(t, "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project,
		"--filter", "label=com.docker.compose.service=duq")
	if err != nil || strings.TrimSpace(core) == "" {
		t.Errorf("no container of the core was created: %v\n%s", err, core)
	}
}

// postgresImage returns the image of the service postgres of compose.yaml, which has getent.
func postgresImage(t *testing.T) string {
	t.Helper()
	for line := range strings.Lines(deploy.Compose) {
		if image, ok := strings.CutPrefix(strings.TrimSpace(line), "image: ghcr.io/duq-ecosystem/mirror/postgres:"); ok {
			return "ghcr.io/duq-ecosystem/mirror/postgres:" + image
		}
	}
	t.Fatal("compose.yaml has no image of postgres")
	return ""
}

func TestWithTheProfileTheRuntimesServiceIsHealthyAndReachesOnlyTheCore(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	image := builtImage(t)
	envFile := stackEnv(t, image, "runtime")
	project := uniqueProject(t)
	compose := func(args ...string) (string, error) {
		return run(t, "docker", append([]string{"compose", "--project-name", project, "--env-file", envFile}, args...)...)
	}
	t.Cleanup(func() {
		if out, err := compose("down", "-v"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	if out, err := compose("up", "-d", "--wait", "postgres", "engine"); err != nil {
		t.Fatalf("docker compose up: %v\n%s", err, out)
	}
	// A container of the service duq under its name, on its networks, that keeps running without a credential of
	// the channel: it serves an engine port of its own.
	core := project + "-core"
	if out, err := compose("run", "-d", "--name", core, "--use-aliases", "-e", "DUQ_ENGINE_GRPC_ADDR=:9092", "duq", "engine"); err != nil {
		t.Fatalf("docker compose run duq: %v\n%s", err, out)
	}
	// docker compose down leaves a container of docker compose run running; it is removed first.
	t.Cleanup(func() {
		if out, err := run(t, "docker", "rm", "-f", core); err != nil {
			t.Errorf("docker rm: %v\n%s", err, out)
		}
	})
	id, err := compose("ps", "-q", "engine")
	if err != nil || strings.TrimSpace(id) == "" {
		t.Fatalf("docker compose ps engine: %v\n%s", err, id)
	}
	resolve := func(name string) error {
		out, err := run(t, "docker", "run", "--rm", "--network", "container:"+strings.TrimSpace(id), postgresImage(t),
			"getent", "hosts", name)
		t.Logf("getent hosts %s: %v\n%s", name, err, out)
		return err
	}
	if err := resolve("duq"); err != nil {
		t.Errorf("the service engine does not resolve duq: %v", err)
	}
	if err := resolve("postgres"); err == nil {
		t.Error("the service engine resolves postgres")
	}
}

func TestTheStackHasNoContainerOfNATS(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	envFile := stackEnv(t, builtImage(t), "")
	project := uniqueProject(t)
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "down", "-v"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	if out, err := run(t, "docker", "compose", "--project-name", project, "--env-file", envFile, "create"); err != nil {
		t.Fatalf("docker compose create: %v\n%s", err, out)
	}

	services, err := run(t, "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+project,
		"--format", `{{.Label "com.docker.compose.service"}}`)
	if err != nil {
		t.Fatalf("docker ps: %v\n%s", err, services)
	}
	if got := strings.Fields(services); len(got) == 0 || slices.Contains(got, "nats") {
		t.Errorf("the stack has the containers of %q, want some and none of nats", got)
	}
}

// TestTheEdgeServesThePublicAddress reads the stack of a configuration whose public address Duq serves itself:
// caddy validate does not read the command reverse-proxy, so docker compose config is what checks it.
func TestTheEdgeServesThePublicAddress(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	env := exampleEnv()
	lines := make([]string, 0, len(env))
	for _, line := range env {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "DUQ_ENGINE":
			line = key + "=antigravity"
		case "COMPOSE_PROFILES":
			line = key + "=runtime,edge"
		case "DUQ_PUBLIC_URL":
			line = key + "=https://duq.example"
		case "DUQ_PUBLIC_HOST":
			line = key + "=duq.example"
		case "DUQ_PUBLIC_EDGE":
			line = key + "=true"
		}
		lines = append(lines, line)
	}
	envFile := writeEnvFile(t, lines)

	out, err := run(t, "docker", "compose", "--project-name", uniqueProject(t), "--env-file", envFile, "config",
		"--format", "json")
	if err != nil {
		t.Fatalf("docker compose config: %v\n%s", err, out)
	}
	var stack struct {
		Services map[string]struct {
			Command []string `json:"command"`
			Ports   []struct {
				Target    int    `json:"target"`
				Published string `json:"published"`
			} `json:"ports"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &stack); err != nil {
		t.Fatalf("docker compose config is not JSON: %v\n%s", err, out)
	}
	edge, ok := stack.Services["edge"]
	if !ok {
		t.Fatalf("the stack has no service edge:\n%s", out)
	}
	if want := []string{"caddy", "reverse-proxy", "--from", "duq.example", "--to", "duq:8081"}; !slices.Equal(edge.Command, want) {
		t.Errorf("the command of edge is %q, want %q", edge.Command, want)
	}
	ports := make([]string, 0, len(edge.Ports))
	for _, p := range edge.Ports {
		ports = append(ports, fmt.Sprintf("%s:%d", p.Published, p.Target))
	}
	if want := []string{"80:80", "443:443"}; !slices.Equal(ports, want) {
		t.Errorf("the ports of edge are %q, want %q", ports, want)
	}
}
