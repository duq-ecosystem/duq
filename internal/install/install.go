// Package install sets Duq up on the machine it runs on, and upgrades it: it writes the configuration into the
// install directory, signs the engine in, starts the stack and installs the node.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/atomicfile"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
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
	// Environ is the same environment as KEY=value lines: what a program the installer starts runs with.
	Environ []string
	// Transport carries the installer's HTTP calls.
	Transport http.RoundTripper
	// Home is the home directory of the installing user.
	Home string
	// Screen shows the questions and the steps.
	Screen screen.Screen
}

// closing is the last line of an installation; after a pairing the styled screen shows the default channel's closing
// line under it.
const closing = "Duq is installed."

// Run installs Duq into the install directory, or upgrades the installation there: it writes compose.yaml and .env,
// hands the default channel's credential to the store of secrets when it keeps none the platform accepts, gives the
// core the node's key, pairs the owner when there is none, signs the engine in when it is signed out, starts the stack and installs the
// node. A command that fails ends it.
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
	values := parseEnv(text)
	setup, err := pairingOf(values[keyDefaultChannel])
	if err != nil {
		return err
	}
	paired, err := credentialAndOwner(ctx, o, existing, values, setup)
	if err != nil {
		return err
	}
	if err := signIn(ctx, o, values[keyEngine]); err != nil {
		return err
	}
	node := filepath.Join(o.Dir, "duq-node")
	start, err := starting(o.Dir, values[keyEngine])
	if err != nil {
		return err
	}
	if err := o.Screen.Step(ctx, "Starting Duq", commands(o, start...)); err != nil {
		return err
	}
	err = o.Screen.Step(ctx, "Node", commands(o,
		compose(o.Dir, "cp", "duq:/usr/local/bin/duq-node", node),
		[]string{node, "install", "--env-file", filepath.Join(o.Dir, ".env")},
	))
	if err != nil {
		return err
	}
	return o.Screen.Done(closing, closingNote(setup, paired))
}

// closingNote returns the line under the closing of an installation whose default channel's installation is setup:
// the channel's closing line when the run paired the owner, and none otherwise.
func closingNote(setup *channeladapter.Install, paired bool) string {
	if !paired {
		return ""
	}
	return setup.Texts.Written
}

// credentialAndOwner brings the database up, hands the credential of the default channel, whose
// installation is setup, to the store of secrets unless it keeps one the platform accepts, gives the core the node's
// key, and pairs the owner unless one is paired; existing and values are the variables of the existing .env and of the
// written one. It returns whether it paired the owner.
func credentialAndOwner(ctx context.Context, o Options, existing, values map[string]string, setup *channeladapter.Install) (bool, error) {
	kept, paired, err := databaseStep(ctx, o)
	if err != nil {
		return false, err
	}
	err = keepCredential(ctx, o, setup.Credential, configured(values), kept, func(ctx context.Context, credential string) error {
		return runCommand(handOver(ctx, o, credential))
	})
	if err != nil {
		return false, err
	}
	if err := runCommand(giveNodeKey(ctx, o, values[keyNodeName], values[keyNodeKey])); err != nil {
		return false, err
	}
	return pairOwner(ctx, o, existing, setup.OldOwner, paired)
}

// configured returns the variables of the written .env by name; an absent or empty one is an error that names it.
func configured(values map[string]string) func(context.Context, string) (string, error) {
	return func(_ context.Context, key string) (string, error) {
		value := values[key]
		if value == "" {
			return "", fmt.Errorf("%s: not set", key)
		}
		return value, nil
	}
}

// runCommand runs cmd; a failure names its command line.
func runCommand(cmd *exec.Cmd) error {
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), err)
	}
	return nil
}

// signIn asks the engine named name, in the service of the stack that runs it, whether it is signed in and, when it
// answers that it is not, runs its sign-in there on the installer's terminal: the runtime's own sign-in on its own
// screen, or Duq's question. The database is up: the step Database started it.
func signIn(ctx context.Context, o Options, name string) error {
	service, err := engineService(name)
	if err != nil {
		return err
	}
	signedIn, err := done(ctx, o, loginStatus(o.Dir, service), o.Out, o.Err)
	if err != nil || signedIn {
		return err
	}
	return dialogue(ctx, o, []string{service, "login"})
}

// engineService returns the service of the stack that runs the engine named name: engine for an adapter with a
// runtime, duq otherwise.
func engineService(name string) (string, error) {
	adapter, err := engineAdapter(name)
	if err != nil {
		return "", err
	}
	if adapter.Runtime {
		return "engine", nil
	}
	return "duq", nil
}

// starting returns the commands that start the stack for the engine named name. For an adapter without a runtime
// they first remove the runtime's service, which Docker Compose leaves running once its profile is not active.
func starting(dir, name string) ([][]string, error) {
	adapter, err := engineAdapter(name)
	if err != nil {
		return nil, err
	}
	up := compose(dir, "up", "-d", "--wait")
	if adapter.Runtime {
		return [][]string{up}, nil
	}
	return [][]string{compose(dir, "--profile", "runtime", "rm", "--stop", "--force", "engine"), up}, nil
}

// loginStatus returns the command that asks the engine in service of the install directory dir whether it is signed in.
func loginStatus(dir, service string) []string {
	return quiet(dir, "run", "--rm", "-T", service, "login", "--status")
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
	args := quiet(o.Dir, append(run, step...)...)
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
			if err := runCommand(cmd); err != nil {
				return err
			}
		}
		return nil
	}
}

// compose returns the docker compose command line with args for the install directory dir.
func compose(dir string, args ...string) []string {
	return append([]string{"docker", "compose", "--project-directory", dir}, args...)
}

// quiet returns the docker compose command line with args for the install directory dir, without progress lines.
func quiet(dir string, args ...string) []string {
	return compose(dir, append([]string{"--progress", "quiet"}, args...)...)
}

// inCore returns the command that runs duq with args in the core's container, with stdin on its standard input.
func inCore(ctx context.Context, o Options, stdin string, args ...string) *exec.Cmd {
	cmd := command(ctx, o, quiet(o.Dir, append([]string{"run", "--rm", "-T", "duq"}, args...)...))
	cmd.Stdin = strings.NewReader(stdin)
	return cmd
}

// command returns the command of args, run in the install directory on the installer's streams with the installer's
// environment.
func command(ctx context.Context, o Options, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // G204: the installer's commands are named by this package.
	cmd.Dir = o.Dir
	cmd.Env = environment(o.Environ)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = o.In, o.Out, o.Err
	return cmd
}

// environment returns the environment of a command the installer starts: the lines of environ, then those of extra.
// It is never nil, so that a command inherits nothing of the installer's process.
func environment(environ []string, extra ...string) []string {
	return append(append(make([]string, 0, len(environ)+len(extra)), environ...), extra...)
}

// replace replaces the file at path whole with content, with the mode 0600 whatever the umask.
func replace(path, content string) error {
	return atomicfile.Write(path, []byte(content), 0o600)
}
