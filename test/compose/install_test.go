package compose

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	engineregistry "github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install/screen/screentest"
)

// watch starts reading what is drawn on the terminal whose controlling side is keyboard, until its read ends, as it
// does with EIO once the terminal's side is closed.
func watch(t *testing.T, keyboard *os.File) *screentest.Screen {
	t.Helper()
	s := screentest.New(40, 120)
	go func() {
		defer s.Close()
		if _, err := io.Copy(s, keyboard); !errors.Is(err, syscall.EIO) {
			t.Error(err)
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
	// installer reaches the key question. Nothing asks the platform, so the credential has no platform's form.
	token := "credential"
	image := builtImage(t)
	dir := installation(t, image)
	withOwner(t, dir, token)
	interruptInstaller(t, image, dir, nil, []string{defaultCredential(t).Variable + "=" + token}, signInQuestion(t, withoutRuntime(t)))
}

// errAsked ends the sign-in that firstQuestion is asked in.
var errAsked = errors.New("asked")

// firstQuestion is the dialogue of a sign-in that records the first question and ends the sign-in with errAsked.
type firstQuestion struct {
	question string
}

func (q *firstQuestion) Ask(_ context.Context, question string) (string, error) {
	q.question = question
	return "", errAsked
}

func (*firstQuestion) Check(context.Context, func(context.Context) error) error {
	return errors.New("the sign-in checked an answer before it asked")
}

// signInQuestion returns the first question the sign-in of the engine adapter name asks in Duq's dialogue.
func signInQuestion(t *testing.T, name string) string {
	t.Helper()
	d := &firstQuestion{}
	err := engineregistry.Adapters()[name].Login(t.Context(), engineadapter.Config{}, d, engineadapter.Terminal{})
	if !errors.Is(err, errAsked) {
		t.Fatalf("Login of the engine %s = %v; want errAsked at its first question", name, err)
	}
	return d.question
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
	}{{stdin: token, args: []string{"credential"}}, {stdin: "", args: []string{"pair", "--external-id", "42"}}} {
		cmd := exec.CommandContext(t.Context(), "docker", append([]string{"compose", "--project-directory", dir, "run", "--rm", "-T", //nolint:gosec // G204: docker compose run with the test's own arguments.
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
		screen.UntilClosed()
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
		screen.WaitFor(t, text)
	}
	if _, err := io.WriteString(keyboard, "\x03"); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 130 {
		t.Errorf("Wait() of the installer after Ctrl-C = %v; want the exit status 130", err)
	}
	termios, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if termios.Lflag&(unix.ECHO|unix.ICANON) != unix.ECHO|unix.ICANON {
		t.Errorf("the terminal's lflag after the installer = %#o; want ECHO and ICANON set", termios.Lflag)
	}
	// Closing the terminal's side ends the reading of the controlling side once every program has left it.
	if err := tty.Close(); err != nil {
		t.Fatal(err)
	}
	shownLast := screen.UntilClosed()
	if got := strings.Count(shownLast, "duq: interrupted"); got != 1 || !slices.Contains(strings.Split(shownLast, "\n"), "duq: interrupted") {
		t.Errorf("the installer after Ctrl-C shows `duq: interrupted` %d times; want once on a line of its own:\n%s", got, shownLast)
	}
}

// defaultCredential returns the credential of the default channel of .env.example.
func defaultCredential(t *testing.T) channeladapter.Credential {
	t.Helper()
	for _, line := range exampleEnv() {
		if name, ok := strings.CutPrefix(line, "DUQ_DEFAULT_CHANNEL="); ok {
			adapter, err := registry.Get(name, nil)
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
	return channeladapter.Credential{}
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
		t.Errorf("the installer printed %q before its first question; want %q", shown.String(), options.String()+question)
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
		t.Errorf("Wait() of the installer after SIGINT = %v; want the exit status 130", err)
	}
	if stderr.String() != "duq: interrupted\n" {
		t.Errorf("the installer's standard error after SIGINT = %q; want %q", stderr.String(), "duq: interrupted\n")
	}
}

func TestThePipedAnswerAfterTheStatusesReachesItsQuestion(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	image := builtImage(t)
	// The installation names everything but the credential, so the credential's question is the first one, asked
	// after the statuses of the step Database; its one answer has not the form of a credential, so the question is
	// asked again, and the end of the answers ends the installer.
	cmd := exec.CommandContext(t.Context(), installer(t, image, t.TempDir()), "install", "--dir", installation(t, image)) //nolint:gosec // G204: the installer the test took out of the image.
	cmd.Env = append(os.Environ(), "DUQ_IMAGE="+image)
	cmd.Stdin = strings.NewReader("not a credential\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err == nil {
		t.Errorf("Run() of the installer with one answer that is not a credential = nil; want an error\nstdout:\n%s", stdout.String())
	}
	prompt := defaultCredential(t).Prompt
	if got := strings.Count(stdout.String(), prompt); got != 2 {
		t.Errorf("the installer asked %q %d times; want twice, else the answer was taken before it\nstdout:\n%s\nstderr:\n%s",
			prompt, got, stdout.String(), stderr.String())
	}
}

// withoutRuntime returns the first name, in sorted order, of an engine adapter without a runtime.
func withoutRuntime(t *testing.T) string {
	t.Helper()
	adapters := engineregistry.Adapters()
	for _, name := range slices.Sorted(maps.Keys(adapters)) {
		if !adapters[name].Runtime {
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
	adapters := registry.Adapters(nil)
	for _, name := range slices.Sorted(maps.Keys(adapters)) {
		if adapters[name].Install != nil {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatal("no channel adapter implements the pairing")
	}
	return names
}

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
			if i := strings.LastIndex(value, ":"); i >= 0 {
				repository = value[:i]
			}
		}
	}
	if repository == "" {
		t.Fatal(".env.example has no DUQ_IMAGE of the form <repository>:<tag>")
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
