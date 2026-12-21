package compose

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/creack/pty"
	"github.com/vito/midterm"
	"golang.org/x/sys/unix"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	engineregistry "github.com/duq-ecosystem/duq/internal/engine/registry"
)

// terminalScreen is what programs draw on a pseudo-terminal, read with a terminal emulator.
type terminalScreen struct {
	mu      sync.Mutex
	changed *sync.Cond
	vt      *midterm.Terminal
	closed  bool
}

// text returns the rows of the screen without the spaces at their ends.
func (s *terminalScreen) text() string {
	rows := make([]string, 0, len(s.vt.Content))
	for _, row := range s.vt.Content {
		rows = append(rows, strings.TrimRight(string(row), " "))
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n")
}

// waitFor waits until the screen holds text and returns it.
func (s *terminalScreen) waitFor(t *testing.T, text string) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for !strings.Contains(s.text(), text) {
		if s.closed {
			t.Fatalf("the screen holds no %q:\n%s", text, s.text())
		}
		s.changed.Wait()
	}
	return s.text()
}

// untilClosed waits until the reading of the screen has ended and returns the screen.
func (s *terminalScreen) untilClosed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for !s.closed {
		s.changed.Wait()
	}
	return s.text()
}

// watch starts reading what is drawn on the terminal whose controlling side is keyboard.
func watch(t *testing.T, keyboard *os.File) *terminalScreen {
	t.Helper()
	s := &terminalScreen{vt: midterm.NewTerminal(40, 120)}
	s.changed = sync.NewCond(&s.mu)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := keyboard.Read(buf)
			s.mu.Lock()
			if _, werr := s.vt.Write(buf[:n]); werr != nil {
				t.Error(werr)
			}
			s.closed = err != nil
			s.changed.Broadcast()
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

// installer copies the program duq out of image into dir, as install.sh does, and returns its path.
func installer(t *testing.T, image, dir string) string {
	t.Helper()
	out, err := run(t, "docker", "create", image)
	if err != nil {
		t.Fatalf("docker create: %v\n%s", err, out)
	}
	container := strings.TrimSpace(out)
	path := filepath.Join(dir, "duq")
	out, err = run(t, "docker", "cp", "--quiet", container+":/usr/local/bin/duq", path)
	if err != nil {
		t.Fatalf("docker cp: %v\n%s", err, out)
	}
	if out, err := run(t, "docker", "rm", container); err != nil {
		t.Fatalf("docker rm: %v\n%s", err, out)
	}
	return path
}

func TestCtrlCAtTheKeyQuestionOfTheInstallerPrintsOneLine(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	// The installation has an owner, and the credential of the environment is kept without a question, so the
	// installer reaches the key question.
	token := "123456:" + strings.Repeat("A", 35)
	image := builtImage(t)
	dir := installation(t, image)
	withOwner(t, dir, token)
	interruptInstaller(t, image, dir, nil, []string{defaultCredential(t).Variable + "=" + token}, "API key of the model provider")
}

// withOwner keeps token as the credential of the default channel of the installation in dir and pairs the owner 42
// there, as an installation that has an owner.
func withOwner(t *testing.T, dir, token string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(deploy.Compose), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		stdin string
		args  []string
	}{{token, []string{"credential"}}, {"", []string{"pair", "--external-id", "42"}}} {
		cmd := exec.CommandContext(t.Context(), "docker", append([]string{"compose", "--project-directory", dir, "run", "--rm", "-T", //nolint:gosec // G204: the commands of the test.
			"duq"}, step.args...)...)
		cmd.Stdin = strings.NewReader(step.stdin)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("duq %s: %v\n%s", step.args, err, out)
		}
	}
}

func TestCtrlCAtTheDatabaseStepOfTheInstallerEndsIt(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	// The terminal is the installer's controlling terminal, as a login's is: Ctrl-C there is the SIGINT of its line
	// discipline.
	image := builtImage(t)
	interruptInstaller(t, image, installation(t, image), &syscall.SysProcAttr{Setsid: true, Setctty: true}, nil, "Database")
}

func TestCtrlCAtTheTokenFieldEndsTheInstaller(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	image := builtImage(t)
	interruptInstaller(t, image, installation(t, image), nil, nil, "✓ Database", defaultCredential(t).Title)
}

// interruptInstaller starts the installer of image of the installation in dir on a pseudo-terminal, with the variables env and the process attributes attr, waits until the screen holds each
// of shown in turn and presses Ctrl-C. It requires that the installer ends with 130, the terminal has its echo and
// line editing back, and it shows `duq: interrupted` once, on a line of its own. A cleanup closes both sides of the
// terminal and waits until the screen is no longer read.
func interruptInstaller(t *testing.T, image, dir string, attr *syscall.SysProcAttr, env []string, shown ...string) {
	t.Helper()
	keyboard, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	screen := watch(t, keyboard)
	t.Cleanup(func() {
		if err := tty.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
		if err := keyboard.Close(); err != nil {
			t.Error(err)
		}
		screen.untilClosed()
	})
	if err := pty.Setsize(tty, &pty.Winsize{Rows: 40, Cols: 120}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), installer(t, image, t.TempDir()), "install", "--dir", dir) //nolint:gosec // G204: the installer the test took out of the image.
	cmd.Env = append(append(os.Environ(), "TERM=xterm-256color", "DUQ_IMAGE="+image), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = attr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for _, text := range shown {
		screen.waitFor(t, text)
	}
	if _, err := io.WriteString(keyboard, "\x03"); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 130 {
		t.Errorf("the installer ended with %v, want the exit status 130", err)
	}
	termios, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if termios.Lflag&(unix.ECHO|unix.ICANON) != unix.ECHO|unix.ICANON {
		t.Errorf("the terminal is left without echo or line editing: lflag %#o", termios.Lflag)
	}
	// Closing the terminal's side ends the reading of the controlling side once every program has left it.
	if err := tty.Close(); err != nil {
		t.Fatal(err)
	}
	shownLast := screen.untilClosed()
	if got := strings.Count(shownLast, "duq: interrupted"); got != 1 || !slices.Contains(strings.Split(shownLast, "\n"), "duq: interrupted") {
		t.Errorf("the terminal shows `duq: interrupted` %d times, want once on a line of its own:\n%s", got, shownLast)
	}
}

// defaultCredential returns the credential of the default channel of .env.example.
func defaultCredential(t *testing.T) channel.Credential {
	t.Helper()
	for _, line := range exampleEnv() {
		if name, ok := strings.CutPrefix(line, "DUQ_DEFAULT_CHANNEL="); ok {
			adapter, err := registry.Get(name)
			if err != nil {
				t.Fatal(err)
			}
			if adapter.Install == nil {
				t.Fatalf("the default channel %s does not implement the pairing", name)
			}
			return adapter.Install.Credential
		}
	}
	t.Fatal(".env.example has no DUQ_DEFAULT_CHANNEL")
	return channel.Credential{}
}

// installation returns an install directory whose .env names an engine without a runtime, a key of the store, a key of
// the node and a public address served by the owner's web server, of image: the installer asks for the key in the
// core's container, and asks nothing of the public address.
func installation(t *testing.T, image string) string {
	t.Helper()
	dir := t.TempDir()
	key := strings.Repeat("ab", 32)
	lines := exampleEnvWith(map[string]string{"COMPOSE_PROJECT_NAME": uniqueProject(t), "DUQ_IMAGE": image,
		"DUQ_HTTP_PORT": freePort(t), "DUQ_NODES_PORT": freePort(t), "DUQ_PUBLIC_PORT": freePort(t), "DUQ_ENGINE": withoutRuntime(t),
		"DUQ_ENGINE_URL": "http://127.0.0.1:1", "DUQ_STORE_KEY": key, "DUQ_NODE_KEY": key,
		"DUQ_PUBLIC_URL": "https://duq.example"})
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-directory", dir, "down", "-v"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})
	return dir
}

func TestInterruptAtAQuestionEndsTheInstaller(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	image := builtImage(t)
	// The answers come from a pipe that nobody writes to, so the installer waits at its first question.
	answers, unanswered, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(answers.Close(), unanswered.Close()); err != nil {
			t.Error(err)
		}
	})
	cmd := exec.CommandContext(t.Context(), installer(t, image, t.TempDir()), "install", "--dir", t.TempDir()) //nolint:gosec // G204: the installer the test took out of the image.
	cmd.Env = []string{"HOME=" + t.TempDir()}
	cmd.Stdin = answers
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// The question ends without a newline: the output is read rune by rune until it is printed.
	shownOut := bufio.NewScanner(stdout)
	shownOut.Split(bufio.ScanRunes)
	names := offeredChannels(t)
	question := fmt.Sprintf("Channel [1-%d]: ", len(names))
	var shown strings.Builder
	for !strings.HasSuffix(shown.String(), question) && shownOut.Scan() {
		shown.WriteString(shownOut.Text())
	}
	var options strings.Builder
	for i, name := range names {
		fmt.Fprintf(&options, "%d) %s\n", i+1, name)
	}
	if shown.String() != options.String()+question {
		t.Errorf("the installer printed %q before its first question, want %q", shown.String(), options.String()+question)
	}
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, stdout); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 130 {
		t.Errorf("the installer ended with %v, want the exit status 130", err)
	}
	if stderr.String() != "duq: interrupted\n" {
		t.Errorf("stderr %q, want %q", stderr.String(), "duq: interrupted\n")
	}
}

// withoutRuntime returns the name of an engine adapter without a runtime.
func withoutRuntime(t *testing.T) string {
	t.Helper()
	for name, adapter := range engineregistry.Adapters() {
		if !adapter.Runtime {
			return name
		}
	}
	t.Fatal("every engine adapter has a runtime")
	return ""
}

// offeredChannels returns the names of the channel adapters the installer offers, in the order of its menu.
func offeredChannels(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Install != nil {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatal("no channel adapter implements the pairing")
	}
	return names
}
