package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// revision is the build revision the harness links into the programs.
const revision = "e2e"

const coverPackages = "./cmd/...,./internal/bus/...,./internal/version/...," +
	"./internal/migrations/...,./internal/dialog/...,./internal/agent/...,./internal/engine/...,./internal/channel/...," +
	"./internal/journal/...,./internal/inbox/...,./internal/install/...,./internal/models/...,./internal/credentials/..."

var (
	repoRoot  string
	binDir    string
	coverDir  string
	natsImage string
	pgDSN     string
	natsURL   string
	builds    = map[string]build{}
)

type build struct {
	path string
	err  error
}

func TestMain(m *testing.M) {
	code, err := setUp(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func setUp(m *testing.M) (int, error) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return 0, err
	}
	repoRoot = root
	coverDir = filepath.Join(root, ".testout", "covdata")
	if err := os.RemoveAll(coverDir); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(coverDir, 0o750); err != nil {
		return 0, err
	}
	binDir, err = os.MkdirTemp("", "duq-e2e-")
	if err != nil {
		return 0, err
	}
	defer removeBinDir()

	pgImage, nImage, err := composeImages()
	if err != nil {
		return 0, err
	}
	natsImage = nImage

	ctx := context.Background()
	pg, err := postgres.Run(ctx, pgImage, postgres.BasicWaitStrategies())
	defer terminate(pg)
	if err != nil {
		return 0, err
	}
	pgDSN, err = pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return 0, err
	}
	bus, err := tcnats.Run(ctx, natsImage)
	defer terminate(bus)
	if err != nil {
		return 0, err
	}
	natsURL, err = bus.ConnectionString(ctx)
	if err != nil {
		return 0, err
	}
	return m.Run(), nil
}

func removeBinDir() {
	if err := os.RemoveAll(binDir); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: remove build directory:", err)
	}
}

func terminate(c testcontainers.Container) {
	if err := testcontainers.TerminateContainer(c); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: terminate container:", err)
	}
}

// composeImages reads the Postgres and NATS image names from compose.yaml, the single source of both.
func composeImages() (pg, nats string, err error) {
	cmd := exec.Command("docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("docker compose config: %w", err)
	}
	var config struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal(out, &config); err != nil {
		return "", "", err
	}
	return config.Services["postgres"].Image, config.Services["nats"].Image, nil
}

// binary builds a program on first use and returns its path. Names: duq, duq-node (with the revision),
// duq-norev, duq-node-norev (without it), systemctl (the systemctl double, alone in its directory), antigravity
// (the engine double, built under the vendor's executable name agy, alone in its directory), chatapi (the double of
// a model provider, alone in its directory), claude (the double of the Claude CLI, alone in its directory), docker and
// curl (the doubles of the installer, together in their directory).
func binary(t *testing.T, name string) string {
	t.Helper()
	b, ok := builds[name]
	if !ok {
		b = buildBinary(name)
		builds[name] = b
	}
	if b.err != nil {
		t.Fatalf("build %s: %v", name, b.err)
	}
	return b.path
}

func buildBinary(name string) build {
	path := filepath.Join(binDir, name)
	args := []string{"build", "-o", path}
	var pkg string
	switch name {
	case "duq", "duq-node":
		args = append(args, "-race", "-cover", "-coverpkg="+coverPackages,
			"-ldflags", "-X github.com/duq-ecosystem/duq/internal/version.Revision="+revision)
		pkg = "./cmd/" + name
	case "duq-norev", "duq-node-norev":
		args = append(args, "-race", "-cover", "-coverpkg="+coverPackages)
		pkg = "./cmd/" + strings.TrimSuffix(name, "-norev")
	case "systemctl":
		path = filepath.Join(binDir, "fake", "systemctl")
		args = []string{"build", "-o", path}
		pkg = "./test/doubles/systemctl"
	case "antigravity":
		path = filepath.Join(binDir, "antigravity", "agy")
		args = []string{"build", "-o", path}
		pkg = "./test/doubles/antigravity"
	case "chatapi":
		path = filepath.Join(binDir, "chatapi", "chatapi")
		args = []string{"build", "-o", path}
		pkg = "./test/doubles/chatapi"
	case "claude":
		path = filepath.Join(binDir, "claude", "claude")
		args = []string{"build", "-o", path}
		pkg = "./test/doubles/claude"
	case "docker", "curl":
		path = filepath.Join(binDir, "doubles", name)
		args = []string{"build", "-o", path}
		pkg = "./test/doubles/" + name
	default:
		return build{err: fmt.Errorf("unknown program %s", name)}
	}
	cmd := exec.Command("go", append(args, pkg)...)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		return build{err: fmt.Errorf("%w\n%s", err, out)}
	}
	return build{path: path}
}

// proc is a program started by a test. Its standard output is read line by line by the test; its standard error is
// collected and available once the program has exited.
type proc struct {
	t      *testing.T
	cmd    *exec.Cmd
	out    *bufio.Scanner
	stderr *bytes.Buffer
	exited bool
	code   int
}

// start runs a program with exactly the given environment plus GOCOVERDIR. A program still running at the end of
// the test receives SIGTERM and must exit with code 0.
func start(t *testing.T, path string, env []string, args ...string) *proc {
	t.Helper()
	return startWithInput(t, path, env, nil, args...)
}

// startWithInput is start with a pipe that delivers input as the program's standard input; a nil input is an empty
// standard input.
func startWithInput(t *testing.T, path string, env []string, input io.Reader, args ...string) *proc {
	t.Helper()
	cmd := exec.Command(path, args...)
	cmd.Stdin = input
	cmd.Env = append([]string{"GOCOVERDIR=" + coverDir}, env...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p := &proc{t: t, cmd: cmd, out: bufio.NewScanner(stdout), stderr: &bytes.Buffer{}}
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if p.exited {
			return
		}
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Errorf("signal %s: %v", path, err)
		}
		if _, code := p.exit(); code != 0 {
			t.Errorf("%s exited with code %d after SIGTERM; stderr: %s", path, code, p.stderr)
		}
	})
	return p
}

// run starts a program and waits for it to exit.
func run(t *testing.T, path string, env []string, args ...string) (stdout []string, stderr string, code int) {
	t.Helper()
	p := start(t, path, env, args...)
	lines, code := p.exit()
	return lines, p.stderr.String(), code
}

// exit reads the rest of the program's output, waits for it to exit, and returns the lines and the exit code.
func (p *proc) exit() ([]string, int) {
	p.t.Helper()
	var lines []string
	for p.out.Scan() {
		lines = append(lines, p.out.Text())
	}
	err := p.cmd.Wait()
	p.exited = true
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		p.code = 0
	case errors.As(err, &exitErr):
		p.code = exitErr.ExitCode()
	default:
		p.t.Fatalf("wait: %v", err)
	}
	return lines, p.code
}

// waitFor reads output lines until a JSON line whose msg equals msg arrives, and returns it decoded. It fails the
// test when the output ends first.
func (p *proc) waitFor(msg string) map[string]any {
	p.t.Helper()
	for p.out.Scan() {
		line := decodeLine(p.t, p.out.Text())
		if line["msg"] == msg {
			return line
		}
	}
	_, code := p.exit()
	p.t.Fatalf("output ended before a %q line; exit code %d; stderr: %s", msg, code, p.stderr)
	return nil
}

func decodeLine(t *testing.T, text string) map[string]any {
	t.Helper()
	var line map[string]any
	if err := json.Unmarshal([]byte(text), &line); err != nil {
		t.Fatalf("output line is not JSON: %q: %v", text, err)
	}
	return line
}

// nodeEnv is a valid node configuration against the shared bus.
func nodeEnv(name string) []string {
	return []string{
		"DUQ_NODE_NAME=" + name,
		"DUQ_NODE_NATS_URL=" + natsURL,
	}
}

// envValue returns the value of the variable key in env.
func envValue(t *testing.T, env []string, key string) string {
	t.Helper()
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, key+"="); ok {
			return value
		}
	}
	t.Fatalf("environment has no %s", key)
	return ""
}
