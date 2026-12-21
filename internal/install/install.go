// Package install is the application that sets Duq up on the machine it runs on, upgrades it, switches its engine and
// deploys a commit: it writes the configuration into the install directory, signs the engine in, starts the stack and
// installs the node. It reaches the terminal through Screen, Docker Compose through Stack, the host's programs and
// Docker's images through Machine, and the installed core through Core.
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
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Options is what an installation runs with.
type Options struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Env looks a variable up in the environment.
	Env func(string) (string, bool)
	// Home is the home directory of the installing user.
	Home    string
	Screen  Screen
	Stack   Stack
	Machine Machine
	// Engines and Channels are the engine and channel adapters by name.
	Engines  map[string]engineadapter.Adapter
	Channels map[string]channeladapter.Adapter
	// Check checks a channel's credential with its platform, as the channel's check does; lookup returns the variables
	// of the configuration.
	Check func(ctx context.Context, credential channeladapter.Credential, answer string, lookup func(string) (string, bool)) (string, error)
}

// closing is the last line of an installation; after a pairing the styled screen shows the default channel's closing
// line under it.
const closing = "Duq is installed."

// InterruptedStatus is the exit status of a command of Duq that the owner stopped with Ctrl-C.
const InterruptedStatus = 130

// ErrDialogueInterrupted is the error of a dialogue in the stack that ended with InterruptedStatus. The command in the
// container has printed that it was interrupted.
var ErrDialogueInterrupted = errors.New("the dialogue in the container was interrupted")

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
	values, adapter, setup, err := configure(ctx, o)
	if err != nil {
		return err
	}
	place := placed(adapter)
	paired, signedIn, err := credentialAndOwner(ctx, o, setup, values, place)
	if err != nil {
		return err
	}
	if !signedIn {
		// The sign-in of the engine, in the service that runs it, on the installer's terminal: the runtime's own
		// sign-in on its own screen, or Duq's question.
		if err := o.Stack.Dialogue(ctx, place.service, "login"); err != nil {
			return err
		}
	}
	err = o.Screen.Step(ctx, "Starting Duq", func(ctx context.Context, stdout, stderr io.Writer) error {
		return start(ctx, o.Stack, place, stdout, stderr)
	})
	if err != nil {
		return err
	}
	node := filepath.Join(o.Dir, "duq-node")
	err = o.Screen.Step(ctx, "Node", func(ctx context.Context, stdout, stderr io.Writer) error {
		if err := o.Stack.Compose(ctx, []string{"cp", CoreService + ":/usr/local/bin/duq-node", node}, stdout, stderr); err != nil {
			return err
		}
		return o.Machine.Run(ctx, nil, stdout, stderr, node, "install", "--env-file", filepath.Join(o.Dir, ".env"))
	})
	if err != nil {
		return err
	}
	if !paired {
		return o.Screen.Done(closing, "")
	}
	return o.Screen.Done(closing, setup.Texts.Written)
}

// configure writes compose.yaml and .env into the install directory, with what the installation lacks found out and
// the runtime of its engine installed, and returns the variables of .env, the engine adapter and the installation of
// the default channel. A name of neither, or a default channel that does not implement the pairing, ends it before
// .env is written, with an error that names the variable.
func configure(ctx context.Context, o Options) (map[string]string, engineadapter.Adapter, *channeladapter.Install, error) {
	var adapter engineadapter.Adapter
	if err := replace(filepath.Join(o.Dir, "compose.yaml"), deploy.Compose); err != nil {
		return nil, adapter, nil, err
	}
	existing, err := installed(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, adapter, nil, err
	}
	c := newConfiguration(existing, o.Env)
	if err := find(ctx, o, c); err != nil {
		return nil, adapter, nil, err
	}
	setup, err := channelInstall(o.Channels, c.value(keyDefaultChannel))
	if err != nil {
		return nil, adapter, nil, fmt.Errorf("%s: %w", keyDefaultChannel, err)
	}
	if adapter, err = engineAdapter(o.Engines, c.value(keyEngine)); err != nil {
		return nil, adapter, nil, fmt.Errorf("%s: %w", keyEngine, err)
	}
	if err := installRuntime(ctx, o, c, adapter); err != nil {
		return nil, adapter, nil, err
	}
	text, err := c.text(adapter)
	if err != nil {
		return nil, adapter, nil, err
	}
	return parseEnv(text), adapter, setup, replace(filepath.Join(o.Dir, ".env"), text)
}

// credentialAndOwner brings the database up, hands the credential of the default channel, whose installation is
// setup, to the store of secrets unless it keeps one the platform accepts, gives the core the node's key, and pairs the
// owner unless one is paired; values are the variables of the written .env. It returns whether it paired the owner,
// and whether the engine, asked in the service of p that runs it, is signed in.
func credentialAndOwner(ctx context.Context, o Options, setup *channeladapter.Install, values map[string]string,
	p placement,
) (paired, signedIn bool, err error) {
	var kept, owned bool
	err = o.Screen.Step(ctx, "Database", func(ctx context.Context, stdout, stderr io.Writer) error {
		var err error
		// Docker Compose starts the database for the container of the core, which is asked whether the store of
		// secrets keeps a credential of the default channel the platform accepts and whether an owner is paired, and
		// for the container that runs the engine, which is asked whether it is signed in.
		if kept, err = o.Stack.Status(ctx, CoreService, "credential", stdout, stderr); err != nil {
			return err
		}
		if owned, err = o.Stack.Status(ctx, CoreService, "pair", stdout, stderr); err != nil {
			return err
		}
		signedIn, err = o.Stack.Status(ctx, p.service, "login", stdout, stderr)
		return err
	})
	if err != nil {
		return false, false, err
	}
	if !kept {
		credential, err := askCredential(ctx, o, setup.Credential, values)
		if err != nil {
			return false, false, err
		}
		if err := o.Stack.InCore(ctx, credential, "credential"); err != nil {
			return false, false, err
		}
	}
	if err := o.Stack.InCore(ctx, values[keyNodeKey], "node", "--name", values[keyNodeName]); err != nil {
		return false, false, err
	}
	if owned {
		return false, signedIn, nil
	}
	return true, signedIn, o.Stack.Dialogue(ctx, CoreService, "pair")
}

// find finds out what the configuration c lacks, in the order of .env.example: it asks for the default channel among
// the channels that implement the pairing, for the engine, and for the public address, and generates the database
// password, the key of the store and the node's key.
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
	for key, n := range map[string]int{keyPassword: 16, keyStoreKey: secrets.KeySize, keyNodeKey: nodes.KeyDigits / 2} {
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
		return o.Check(ctx, credential, answer, func(key string) (string, bool) {
			value, ok := values[key]
			return value, ok
		})
	})
}

// replace replaces the file at path whole with content, with the mode 0600 whatever the umask.
func replace(path, content string) error {
	return atomicfile.Write(path, []byte(content), 0o600)
}
