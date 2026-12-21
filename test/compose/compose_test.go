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

// exampleEnvWith returns the lines of exampleEnv with the value of every variable of values in place of its own.
func exampleEnvWith(values map[string]string) []string {
	env := exampleEnv()
	for i, line := range env {
		key, _, _ := strings.Cut(line, "=")
		if value, ok := values[key]; ok {
			env[i] = key + "=" + value
		}
	}
	return env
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

// TestTheEdgeServesThePublicAddress reads the stack of a configuration whose public address Duq serves itself:
// caddy validate does not read the command reverse-proxy, so docker compose config is what checks it.
func TestTheEdgeServesThePublicAddress(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	envFile := writeEnvFile(t, exampleEnvWith(map[string]string{"DUQ_ENGINE": "antigravity",
		"COMPOSE_PROFILES": "runtime,edge", "DUQ_PUBLIC_URL": "https://duq.example", "DUQ_PUBLIC_HOST": "duq.example",
		"DUQ_PUBLIC_EDGE": "true"}))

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
