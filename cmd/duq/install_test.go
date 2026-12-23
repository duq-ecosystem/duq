package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: A variable of Duq in the installer's environment reaches no program it starts.
// The programs are those of the installer and of the switch, which build their stack of the host, and those of a
// deployment, which builds its stack and its machine.
func TestAVariableOfDuqInTheInstallersEnvironmentReachesNoProgramItStarts(t *testing.T) {
	t.Parallel()
	var stack compose.Stack
	var machine compose.Machine
	p := program{environ: []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///run/docker.sock",
		"DUQ_HTTP_PORT=9999", "DUQ_TELEGRAM_BOT_TOKEN=secret", "COMPOSE_PROFILES=runtime"},
		open: outside{
			stack: func(s compose.Stack) install.Stack {
				stack = s
				return s
			},
			machine: func(m compose.Machine) install.Machine {
				machine = m
				return m
			},
		}}
	want := []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///run/docker.sock"}

	p.deployment("/opt/duq")

	for name, got := range map[string][]string{
		"the installer's and the switch's programs": p.host("/opt/duq").Environ,
		"the deployment's stack":                    stack.Environ,
		"the deployment's machine":                  machine.Environ,
	} {
		if !slices.Equal(got, want) {
			t.Errorf("the environment of %s is %q; want %q", name, got, want)
		}
	}
}

// loginInterruptStack is an install.Stack in memory whose credential and pairing statuses are yes, whose login status
// is no, and whose login dialogue runs duq login with native and interrupts it at its key question.
type loginInterruptStack struct {
	t      *testing.T
	stderr *os.File
}

func (loginInterruptStack) Compose(context.Context, string, []string, io.Writer, io.Writer) error {
	return nil
}

func (loginInterruptStack) Status(_ context.Context, _, command, _ string, _, _ io.Writer) (bool, error) {
	return command != "login", nil
}

func (loginInterruptStack) InCore(context.Context, string, ...string) (string, error) { return "", nil }

func (s loginInterruptStack) Dialogue(ctx context.Context, _ bool, _, command string) error {
	if command != "login" {
		return nil
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() {
		if cerr := errors.Join(inR.Close(), inW.Close()); cerr != nil {
			s.t.Errorf("closing login stdin pipe: %v", cerr)
		}
	}()
	outR, outW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() {
		if cerr := outR.Close(); cerr != nil {
			s.t.Errorf("closing login stdout reader: %v", cerr)
		}
	}()

	loginCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env := with(with(coreEnvironment(s.t), "DUQ_ENGINE", "native"), "DUQ_ENGINE_URL", "http://provider.invalid")
	p := coreProgram(s.t, inMemory(identitytest.New(), secretstest.New()), "", "rev", env)
	p.in, p.out, p.err = inR, outW, s.stderr

	done := make(chan error, 1)
	go func() {
		runErr := p.run(loginCtx, []string{"login"})
		if cerr := outW.Close(); cerr != nil {
			s.t.Errorf("closing login stdout writer: %v", cerr)
		}
		done <- runErr
	}()

	const prompt = "API key of the model provider: "
	scanner := bufio.NewScanner(outR)
	scanner.Split(bufio.ScanRunes)
	var shown strings.Builder
	for !strings.HasSuffix(shown.String(), prompt) && scanner.Scan() {
		shown.WriteString(scanner.Text())
	}
	if !strings.HasSuffix(shown.String(), prompt) {
		s.t.Errorf("duq login printed %q; want it to end with %q", shown.String(), prompt)
	}
	cancel()
	err = <-done
	if errors.Is(err, errInterrupted) {
		if _, werr := io.WriteString(s.stderr, "duq: interrupted\n"); werr != nil {
			return werr
		}
		return install.ErrDialogueInterrupted
	}
	return err
}

// Pipeline: Ctrl-C at the key question of the installer shows one line.
func TestPipelineCtrlCAtTheKeyQuestionOfTheInstallerShowsOneLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "duq"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var errFile *os.File
	open := closedOutside(t)
	open.executable = func() (string, error) { return filepath.Join(dir, "duq"), nil }
	open.stack = func(compose.Stack) install.Stack { return loginInterruptStack{t: t, stderr: errFile} }
	open.machine = func(compose.Machine) install.Machine { return nil }
	env := with(with(with(coreEnvironment(t), "HOME", t.TempDir()), "DUQ_DEFAULT_CHANNEL", "telegram"), "DUQ_ENGINE", "native")
	p := coreProgram(t, open, "", "rev", env)
	errFile = p.err

	code := run(p, []string{"install"})
	stderr := read(t, p.err.Name())
	if code != programs.StatusInterrupted {
		t.Errorf("duq install after Ctrl-C at the key question exited with %d; want %d\nstderr:\n%s",
			code, programs.StatusInterrupted, stderr)
	}
	if got := strings.Count(stderr, "duq: interrupted"); got != 1 || !slices.Contains(strings.Split(stderr, "\n"), "duq: interrupted") {
		t.Errorf("duq install after Ctrl-C at the key question printed `duq: interrupted` %d times; want once on a line of its own:\n%q",
			got, stderr)
	}
}
