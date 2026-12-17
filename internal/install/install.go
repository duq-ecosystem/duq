// Package install sets Duq up on the machine it runs on, and upgrades it: it writes the configuration into the
// install directory, pairs the owner, starts the stack, installs the node and follows the engine's sign-in.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/bus"
	signinv1 "github.com/duq-ecosystem/duq/internal/gen/duq/signin/v1"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// Options is what an installation runs with.
type Options struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// In delivers the answers; a terminal or a pipe.
	In io.Reader
	// Out receives the questions and the progress.
	Out io.Writer
	Err io.Writer
	// Env looks a variable up in the environment.
	Env func(string) (string, bool)
	// Home is the home directory of the installing user.
	Home string
	// Screen shows the questions and the steps.
	Screen screen.Screen
}

// closing is the last line of an installation, and closingNote what the styled screen shows under it.
const (
	closing     = "Duq is installed."
	closingNote = "It has written to you in Telegram."
)

// Run installs Duq into the install directory, or upgrades the installation there: it writes compose.yaml and .env,
// pairs the owner when there is none, starts the stack, installs the node, and, when the engine is signed out,
// follows its sign-in, which the core leads in the default channel, until the core reports it signed in. A command
// that fails ends it; Ctrl-C ends it without ending the sign-in.
func Run(ctx context.Context, o Options) error {
	if err := o.Screen.Header(); err != nil {
		return err
	}
	if err := replace(filepath.Join(o.Dir, "compose.yaml"), deploy.Compose); err != nil {
		return err
	}
	existing, err := readEnv(filepath.Join(o.Dir, ".env"))
	if err != nil {
		return err
	}
	text, err := configure(ctx, o, existing)
	if err != nil {
		return err
	}
	if err := replace(filepath.Join(o.Dir, ".env"), text); err != nil {
		return err
	}
	if err := pairOwner(ctx, o, existing); err != nil {
		return err
	}
	values := parseEnv(text)
	progress, err := bus.Subscribe("nats://127.0.0.1:"+values[keyNATSPort], "duq-install", bus.SignInProgressSubject)
	if err != nil {
		return fmt.Errorf("follow the sign-in on the bus: %w", err)
	}
	defer progress.Close()
	signedIn, err := done(ctx, o, quiet(o, "run", "--rm", "-T", "duq", "login", "--status"), o.Out, o.Err)
	if err != nil {
		return err
	}
	node := filepath.Join(o.Dir, "duq-node")
	if err := o.Screen.Step(ctx, "Starting Duq", commands(o, compose(o, "up", "-d", "--wait"))); err != nil {
		return err
	}
	err = o.Screen.Step(ctx, "Node", commands(o,
		compose(o, "cp", "duq:/usr/local/bin/duq-node", node),
		[]string{node, "install", "--env-file", filepath.Join(o.Dir, ".env")},
	))
	if err != nil {
		return err
	}
	return finish(ctx, o, signedIn, values[keyDefaultChannel], progress)
}

// finish follows the sign-in in the channel when the engine was signed out, and shows that Duq is installed.
func finish(ctx context.Context, o Options, signedIn bool, channel string, progress *bus.Subscription) error {
	if !signedIn {
		if err := o.Screen.Follow(ctx, fmt.Sprintf(following, channel), signInSteps(progress)); err != nil {
			return err
		}
	}
	return o.Screen.Done(closing, closingNote)
}

// following is the title of the wait for the sign-in, with the name of the default channel.
const following = "Signing in the engine in %s"

// signInSteps returns the steps of the core's sign-in as Follow takes them: the text of each, done at the step that
// signed the engine in, and an error with the text at the step after which the core stops.
func signInSteps(progress *bus.Subscription) func(ctx context.Context) (string, bool, error) {
	return func(ctx context.Context) (string, bool, error) {
		var p signinv1.Progress
		if err := progress.Next(ctx, &p); err != nil {
			return "", false, err
		}
		switch p.GetOutcome() {
		case signinv1.Outcome_OUTCOME_SIGNED_IN:
			return p.GetText(), true, nil
		case signinv1.Outcome_OUTCOME_FAILED:
			return "", false, errors.New(p.GetText())
		default:
			return p.GetText(), false, nil
		}
	}
}

// done runs the status command of args with its output on stdout and stderr, and reports whether it answers that the
// step is done (the exit status 0) or not (1); any other failure is an error.
func done(ctx context.Context, o Options, args []string, stdout, stderr io.Writer) (bool, error) {
	cmd := command(ctx, o, args)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		return false, nil
	}
	return false, fmt.Errorf("%s: %w", strings.Join(args, " "), err)
}

// dialogue runs the command step in the core's container on the installer's terminal, with a terminal of its own when
// the installer has one, which is of the installer's kind (TERM), and without progress lines of Docker Compose. A command the owner stopped with Ctrl-C ends
// the installer with ErrDialogueInterrupted.
func dialogue(ctx context.Context, o Options, step []string) error {
	run := []string{"run", "--rm"}
	if f, ok := o.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		run = append(run, "-e", "TERM")
	} else {
		run = append(run, "-T")
	}
	args := quiet(o, append(run, step...)...)
	err := command(ctx, o, args).Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == interrupted:
		return ErrDialogueInterrupted
	}
	return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
}

// ErrDialogueInterrupted is the error of a dialogue in the core's container that the owner stopped with Ctrl-C. The
// command in the container has printed that it was interrupted.
var ErrDialogueInterrupted = errors.New("the dialogue in the container was interrupted")

// interrupted is the exit status of a command the owner stopped with Ctrl-C.
const interrupted = 130

// commands returns a step that runs the commands of args in order, on the writers of the step; the first that fails
// ends it.
func commands(o Options, args ...[]string) func(ctx context.Context, stdout, stderr io.Writer) error {
	return func(ctx context.Context, stdout, stderr io.Writer) error {
		for _, a := range args {
			cmd := command(ctx, o, a)
			cmd.Stdout, cmd.Stderr = stdout, stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("%s: %w", strings.Join(a, " "), err)
			}
		}
		return nil
	}
}

// compose returns the docker compose command line with args for the install directory.
func compose(o Options, args ...string) []string {
	return append([]string{"docker", "compose", "--project-directory", o.Dir}, args...)
}

// quiet returns the docker compose command line with args for the install directory, without progress lines.
func quiet(o Options, args ...string) []string {
	return compose(o, append([]string{"--progress", "quiet"}, args...)...)
}

// command returns the command of args, run in the install directory on the installer's streams.
func command(ctx context.Context, o Options, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = o.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = o.In, o.Out, o.Err
	return cmd
}

// replace replaces the file at path whole with content, with the mode 0600 whatever the umask, by renaming a written
// temporary file over it. On failure it removes the temporary file.
func replace(path, content string) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	if err := fill(f, path, content); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

func fill(f *os.File, path, content string) error {
	if _, err := f.WriteString(content); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Chmod(0o600); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
