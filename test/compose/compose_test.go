package compose

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

// builtImage returns the image of the checkout tagged with its commit hash, which the pipeline, or the developer,
// built before the tests with
// docker build --build-arg REVISION=<hash> -t ghcr.io/duq-ecosystem/duq:<hash> .
func builtImage(t *testing.T) string {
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
	commit := strings.TrimSpace(out)
	image := repository + ":" + commit
	if out, err := run(t, "docker", "image", "inspect", image); err != nil {
		t.Fatalf("the image %s is not built: %v\n%s", image, err, out)
	}
	return image
}

func TestStackRefusesAMissingRuntime(t *testing.T) {
	image := builtImage(t)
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
