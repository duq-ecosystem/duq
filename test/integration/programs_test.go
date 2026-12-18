package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// revision is the build revision linked into the programs of these tests.
const revision = "integration"

var (
	// binDir holds the programs built for the run; empty until a test needs them.
	binDir string
	// built builds the programs once, for the first test that needs them.
	built = sync.OnceValue(buildPrograms)
)

// buildPrograms builds duq and duq-node under the race detector into a directory of their own, with the revision.
func buildPrograms() error {
	dir, err := os.MkdirTemp("", "duq-integration-")
	if err != nil {
		return err
	}
	binDir = dir
	cmd := exec.Command("go", "build", "-race", "-buildvcs=false", "-o", dir+string(filepath.Separator),
		"-ldflags", "-X github.com/duq-ecosystem/duq/internal/version.Revision="+revision, "./cmd/duq", "./cmd/duq-node")
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// removeBuilds removes the programs built for the run.
func removeBuilds() {
	if binDir == "" {
		return
	}
	if err := os.RemoveAll(binDir); err != nil {
		fmt.Fprintln(os.Stderr, "integration: remove build directory:", err)
	}
}

// binary returns the path of the built program name, duq or duq-node.
func binary(t *testing.T, name string) string {
	t.Helper()
	if err := built(); err != nil {
		t.Fatalf("build the programs: %v", err)
	}
	return filepath.Join(binDir, name)
}

// proc is a program started by a test. Its standard output is read line by line by the test; its standard error is
// collected and available once the program has exited.
type proc struct {
	t      *testing.T
	cmd    *exec.Cmd
	out    *bufio.Scanner
	stderr *bytes.Buffer
	exited bool
}

// start runs a program with exactly the given environment and the race detector options of the test run. A program
// still running at the end of the test receives SIGTERM and must exit with code 0.
func start(t *testing.T, path string, env []string, args ...string) *proc {
	t.Helper()
	cmd := exec.Command(path, args...)
	if options, ok := os.LookupEnv("GORACE"); ok {
		env = append(env, "GORACE="+options)
	}
	cmd.Env = env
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
		return lines, 0
	case errors.As(err, &exitErr):
		return lines, exitErr.ExitCode()
	default:
		p.t.Fatalf("wait: %v", err)
		return nil, 0
	}
}

// waitFor reads output lines until a JSON line whose msg equals msg arrives, and returns it decoded. It fails the
// test when the output ends first.
func (p *proc) waitFor(msg string) map[string]any {
	p.t.Helper()
	for p.out.Scan() {
		if line := decodeLine(p.t, p.out.Text()); line["msg"] == msg {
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

// assertOneLineError checks an exit with code and one standard error line that starts with prefix and contains want.
func assertOneLineError(t *testing.T, code, wantCode int, stderr, prefix, want string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("exit code %d, want %d", code, wantCode)
	}
	if !strings.HasPrefix(stderr, prefix) || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Errorf("stderr %q is not one line starting with %q", stderr, prefix)
	}
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr %q does not contain %q", stderr, want)
	}
}
