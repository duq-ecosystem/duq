// Package install is the application that sets Duq up on the machine it runs on, upgrades it, switches its engine and
// deploys a commit: it writes the configuration into the install directory, signs the engine in, starts the stack and
// installs the node. It reaches the terminal through Screen and Docker Compose through Stack.
package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Options is what an installation, a switch and a deployment run with.
type Options struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Out and Err receive what the commands of the installer print outside a step.
	Out, Err io.Writer
	// Env looks a variable up in the environment.
	Env func(string) (string, bool)
	// Home is the home directory of the installing user.
	Home string
	// Terminal says whether the installer runs on a terminal, which a dialogue in the stack is then given.
	Terminal bool
	Screen   Screen
	Stack    Stack
	// Engines and Channels are the engine and channel adapters by name.
	Engines  map[string]engineadapter.Adapter
	Channels map[string]channeladapter.Adapter
	// Check checks a channel's credential with its platform, as the channel's check does; value returns another
	// variable of the configuration.
	Check func(ctx context.Context, credential channeladapter.Credential, answer string,
		value func(context.Context, string) (string, error)) (string, error)
}

// closing is the last line of an installation; after a pairing the styled screen shows the default channel's closing
// line under it.
const closing = "Duq is installed."

// ErrDialogueInterrupted is the error of a dialogue in the stack that the owner stopped with Ctrl-C. The command in
// the container has printed that it was interrupted.
var ErrDialogueInterrupted = errors.New("the dialogue in the container was interrupted")

// interrupted is the exit status of a command the owner stopped with Ctrl-C.
const interrupted = 130

// errNoPairing is the error of a default channel whose adapter does not implement the pairing.
var errNoPairing = errors.New("the channel does not implement the pairing")

// Run installs Duq into the install directory, or upgrades the installation there: it writes compose.yaml and .env,
// hands the default channel's credential to the store of secrets when it keeps none the platform accepts, gives the
// core the node's key, pairs the owner when there is none, signs the engine in when it is signed out, starts the stack
// and installs the node. A command that fails ends it.
func Run(ctx context.Context, o Options) error {
	if err := o.Screen.Header(); err != nil {
		return err
	}
	values, err := configure(ctx, o)
	if err != nil {
		return err
	}
	setup, err := channelInstall(o.Channels, values[keyDefaultChannel])
	if err != nil {
		return fmt.Errorf("%s: %w", keyDefaultChannel, err)
	}
	paired, err := credentialAndOwner(ctx, o, setup, values)
	if err != nil {
		return err
	}
	place := placed(o.Engines[values[keyEngine]])
	if err := signIn(ctx, o, place); err != nil {
		return err
	}
	err = o.Screen.Step(ctx, "Starting Duq", func(ctx context.Context, stdout, stderr io.Writer) error {
		return start(ctx, o.Stack, place, stdout, stderr)
	})
	if err != nil {
		return err
	}
	node := filepath.Join(o.Dir, "duq-node")
	err = o.Screen.Step(ctx, "Node", func(ctx context.Context, stdout, stderr io.Writer) error {
		if err := o.Stack.Compose(ctx, []string{"cp", "duq:/usr/local/bin/duq-node", node}, stdout, stderr); err != nil {
			return err
		}
		return o.Stack.Program(ctx, nil, stdout, stderr, node, "install", "--env-file", filepath.Join(o.Dir, ".env"))
	})
	if err != nil {
		return err
	}
	if !paired {
		return o.Screen.Done(closing, "")
	}
	return o.Screen.Done(closing, setup.Texts.Written)
}

// configure writes compose.yaml and .env into the install directory, with what the installation lacks found out, and
// returns the variables of .env.
func configure(ctx context.Context, o Options) (map[string]string, error) {
	if err := replace(filepath.Join(o.Dir, "compose.yaml"), deploy.Compose); err != nil {
		return nil, err
	}
	existing, err := installed(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	c := newConfiguration(existing, o.Env)
	if err := find(ctx, o, c); err != nil {
		return nil, err
	}
	text, err := c.text(o.Engines, o.Channels)
	if err != nil {
		return nil, err
	}
	return parseEnv(text), replace(filepath.Join(o.Dir, ".env"), text)
}

// credentialAndOwner brings the database up, hands the credential of the default channel, whose installation is
// setup, to the store of secrets unless it keeps one the platform accepts, gives the core the node's key, and pairs the
// owner unless one is paired; values are the variables of the written .env. It returns whether it paired the owner.
func credentialAndOwner(ctx context.Context, o Options, setup *channeladapter.Install, values map[string]string) (bool, error) {
	var kept, paired bool
	err := o.Screen.Step(ctx, "Database", func(ctx context.Context, stdout, stderr io.Writer) error {
		var err error
		// Docker Compose starts the database for the container of the core, which is asked whether the store of
		// secrets keeps a credential of the default channel the platform accepts, and whether an owner is paired.
		if kept, err = answersYes(ctx, o.Stack, stdout, stderr, "run", "--rm", "-T", "duq", "credential", "--status"); err != nil {
			return err
		}
		paired, err = answersYes(ctx, o.Stack, stdout, stderr, "run", "--rm", "-T", "duq", "pair", "--status")
		return err
	})
	if err != nil {
		return false, err
	}
	if !kept {
		credential, err := askCredential(ctx, o, setup.Credential, values)
		if err != nil {
			return false, err
		}
		if err := o.Stack.InCore(ctx, credential, "credential"); err != nil {
			return false, err
		}
	}
	if err := o.Stack.InCore(ctx, values[keyNodeKey], "node", "--name", values[keyNodeName]); err != nil {
		return false, err
	}
	if paired {
		return false, nil
	}
	return true, dialogue(ctx, o, "duq", "pair")
}

// signIn asks the engine, in the service of p that runs it, whether it is signed in and, when it answers that it is
// not, runs its sign-in there on the installer's terminal: the runtime's own sign-in on its own screen, or Duq's
// question. The database is up: the step Database started it.
func signIn(ctx context.Context, o Options, p placement) error {
	signedIn, err := answersYes(ctx, o.Stack, o.Out, o.Err, "--progress", "quiet", "run", "--rm", "-T", p.service, "login", "--status")
	if err != nil || signedIn {
		return err
	}
	return dialogue(ctx, o, p.service, "login")
}

// find finds out what the configuration c lacks, in the order of .env.example: it asks for the default channel among
// the channels that implement the pairing, for the engine, and for the public address, installs the runtime of an
// engine that has one, and generates the database password, the key of the store and the node's key.
func find(ctx context.Context, o Options, c configuration) error {
	if _, ok := c.current(keyDefaultChannel); !ok {
		name, err := choose(ctx, o.Screen, "Channel", o.Channels, func(a channeladapter.Adapter) (string, bool) {
			if a.Install == nil {
				return "", false
			}
			return a.Install.Description, true
		})
		if err != nil {
			return err
		}
		c.found[keyDefaultChannel] = name
	}
	if _, ok := c.current(keyEngine); !ok {
		name, err := choose(ctx, o.Screen, "Engine", o.Engines, func(a engineadapter.Adapter) (string, bool) {
			return a.Setup.Description, true
		})
		if err != nil {
			return err
		}
		c.found[keyEngine] = name
	}
	if _, ok := c.current(keyPublicURL); !ok {
		address, edge, err := public(ctx, o.Screen, c.value(keyPublicPort))
		if err != nil {
			return err
		}
		c.found[keyPublicURL], c.found[keyPublicEdge] = address, strconv.FormatBool(edge)
	}
	if err := installRuntime(ctx, o, c); err != nil {
		return err
	}
	for key, n := range map[string]int{keyPassword: 16, keyStoreKey: 32, keyNodeKey: nodes.KeyDigits / 2} {
		if _, ok := c.current(key); !ok {
			c.found[key] = random(n)
		}
	}
	return nil
}

// choose offers the adapters by name, those that describe returns a description for, and returns the chosen one's
// name.
func choose[A any](ctx context.Context, s Screen, question string, adapters map[string]A, describe func(A) (string, bool)) (string, error) {
	var options []Option
	for _, name := range slices.Sorted(maps.Keys(adapters)) {
		if description, ok := describe(adapters[name]); ok {
			options = append(options, Option{Name: name, Description: description})
		}
	}
	return s.Choose(ctx, question, options)
}

// askCredential returns the credential of the default channel: the adapter's variable of the installer's environment,
// or else the answer to the adapter's question that its check accepts; values are the variables of the written .env.
func askCredential(ctx context.Context, o Options, credential channeladapter.Credential, values map[string]string) (string, error) {
	if answer, ok := o.Env(credential.Variable); ok && answer != "" {
		return answer, nil
	}
	question := Question{Title: credential.Title, Description: credential.Description, Prompt: credential.Prompt}
	return o.Screen.Ask(ctx, question, func(ctx context.Context, answer string) (string, error) {
		return o.Check(ctx, credential, answer, func(_ context.Context, key string) (string, error) {
			if values[key] == "" {
				return "", fmt.Errorf("%s: not set", key)
			}
			return values[key], nil
		})
	})
}

// answersYes runs docker compose with the args of a status command, with its output on stdout and stderr, and reports
// whether it answers yes (the exit status 0) or no (1); any other failure is an error.
func answersYes(ctx context.Context, stack Stack, stdout, stderr io.Writer, args ...string) (bool, error) {
	err := stack.Compose(ctx, args, stdout, stderr)
	var exit ExitError
	if errors.As(err, &exit) && exit == 1 {
		return false, nil
	}
	return err == nil, err
}

// dialogue runs the command step in a new container of the service of the stack it names first, on the installer's
// terminal, with a terminal of its own of the installer's kind (TERM) when the installer has one, and without progress
// lines of Docker Compose. A command the owner stopped with Ctrl-C ends the installer with ErrDialogueInterrupted.
func dialogue(ctx context.Context, o Options, step ...string) error {
	args := []string{"--progress", "quiet", "run", "--rm", "-T"}
	if o.Terminal {
		args = append(args[:len(args)-1], "-e", "TERM")
	}
	err := o.Stack.Compose(ctx, append(args, step...), o.Out, o.Err)
	var exit ExitError
	if errors.As(err, &exit) && exit == interrupted {
		return ErrDialogueInterrupted
	}
	return err
}

// replace replaces the file at path whole with content, with the mode 0600 whatever the umask.
func replace(path, content string) error {
	return atomicfile.Write(path, []byte(content), 0o600)
}
