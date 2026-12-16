// Package install sets Duq up on the machine it runs on, and upgrades it: it writes the configuration into the
// install directory, signs the engine in, starts the stack and installs the node.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq"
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
}

// closing is the last line of an installation.
const closing = "Duq is installed."

// Run installs Duq into the install directory, or upgrades the installation there: it writes compose.yaml and .env,
// pairs the owner when there is none, signs the engine in when it is signed out, starts the stack and installs the
// node. A command that fails ends it.
func Run(ctx context.Context, o Options) error {
	if err := replace(filepath.Join(o.Dir, "compose.yaml"), duq.Compose); err != nil {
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
	if err := signIn(ctx, o); err != nil {
		return err
	}
	node := filepath.Join(o.Dir, "duq-node")
	steps := [][]string{
		compose(o, "up", "-d", "--wait"),
		compose(o, "cp", "duq:/usr/local/bin/duq-node", node),
		{node, "install", "--env-file", filepath.Join(o.Dir, ".env")},
	}
	for _, args := range steps {
		if err := command(ctx, o, args).Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
		}
	}
	_, err = fmt.Fprintln(o.Out, closing)
	return err
}

// signIn asks the engine in the core's container whether it is signed in and, when it answers that it is not, runs
// its sign-in there on the installer's terminal. Docker Compose starts the database first, for an engine that keeps
// its sign-in there.
func signIn(ctx context.Context, o Options) error {
	return unlessDone(ctx, o, []string{"duq", "login", "--status"}, []string{"duq", "login"})
}

// unlessDone runs the command status in the core's container and, when it answers that the step is not done (the
// exit status 1), runs the command step there on the installer's terminal; any other failure of status ends the
// installer, after the output of status.
func unlessDone(ctx context.Context, o Options, status, step []string) error {
	run := []string{"run", "--rm"}
	if f, ok := o.In.(*os.File); !ok || !term.IsTerminal(int(f.Fd())) {
		run = append(run, "-T")
	}
	asked := compose(o, append(slices.Clone(run), status...)...)
	err := command(ctx, o, asked).Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return nil
	case !errors.As(err, &exitErr) || exitErr.ExitCode() != 1:
		return fmt.Errorf("%s: %w", strings.Join(asked, " "), err)
	}
	done := compose(o, append(run, step...)...)
	if err := command(ctx, o, done).Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(done, " "), err)
	}
	return nil
}

// compose returns the docker compose command line with args for the install directory.
func compose(o Options, args ...string) []string {
	return append([]string{"docker", "compose", "--project-directory", o.Dir}, args...)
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
