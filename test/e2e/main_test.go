package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
)

// revision is the build revision the harness links into the programs.
const revision = "e2e"

var (
	repoRoot  string
	binDir    string
	natsImage string
	natsURL   string
	builds    = map[string]build{}
)

// build is the outcome of building the programs of one variant: the directory that holds them, or the error.
type build struct {
	dir string
	err error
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
	binDir, err = os.MkdirTemp("", "duq-e2e-")
	if err != nil {
		return 0, err
	}
	defer removeBinDir()

	natsImage, err = composeImage("nats")
	if err != nil {
		return 0, err
	}
	defer func() {
		if sharedPostgres != nil {
			terminate(sharedPostgres)
		}
	}()

	ctx := context.Background()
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

// composeImage reads the image of the service from compose.yaml, its single source.
func composeImage(service string) (string, error) {
	cmd := exec.Command("docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	cmd.Dir = filepath.Join(repoRoot, "deploy")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker compose config: %w", err)
	}
	var config struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal(out, &config); err != nil {
		return "", err
	}
	return config.Services[service].Image, nil
}

// binary builds a program on first use and returns its path. Names: duq, duq-node (with the revision),
// duq-norev, duq-node-norev (without it).
func binary(t *testing.T, name string) string {
	t.Helper()
	program, variant := name, "rev"
	if p, ok := strings.CutSuffix(name, "-norev"); ok {
		program, variant = p, "norev"
	}
	if program != "duq" && program != "duq-node" {
		t.Fatalf("unknown program %s", name)
	}
	b, ok := builds[variant]
	if !ok {
		b = buildPrograms(variant)
		builds[variant] = b
	}
	if b.err != nil {
		t.Fatalf("build %s: %v", name, b.err)
	}
	return filepath.Join(b.dir, program)
}

// buildPrograms builds both programs of a variant under the race detector into a directory of their own: rev links
// the revision in, norev does not. The programs are built without version control information, as the product image
// builds them; their revision is the one they are linked with.
func buildPrograms(variant string) build {
	dir := filepath.Join(binDir, variant)
	args := []string{"build", "-race", "-buildvcs=false", "-o", dir + string(filepath.Separator)}
	if variant == "rev" {
		args = append(args, "-ldflags", "-X github.com/duq-ecosystem/duq/internal/version.Revision="+revision)
	}
	cmd := exec.Command("go", append(args, "./cmd/duq", "./cmd/duq-node")...)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		return build{err: fmt.Errorf("%w\n%s", err, out)}
	}
	return build{dir: dir}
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

// start runs a program with exactly the given environment and the race detector options of the test run. A program
// still running at the end of the test receives SIGTERM and must exit with code 0.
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
	cmd.Env = append(raceOptions(), env...)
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

// raceOptions passes GORACE of the test run on to a program built with -race, whose race detector reads it.
func raceOptions() []string {
	if options, ok := os.LookupEnv("GORACE"); ok {
		return []string{"GORACE=" + options}
	}
	return nil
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
