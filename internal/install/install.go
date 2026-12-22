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
	"github.com/duq-ecosystem/duq/internal/programs"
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
	// StoreKeySize is the number of bytes of the key the store of secrets seals under, generated for DUQ_STORE_KEY.
	StoreKeySize int
}

// ProgramDir is the directory of the programs duq and duq-node in the image, where the Dockerfile puts them.
const ProgramDir = "/usr/local/bin"

// closing is the last line of an installation; after a pairing the styled screen shows the default channel's closing
// line under it.
const closing = "Duq is installed."

// ErrDialogueInterrupted is the error of a dialogue in the stack that ended with programs.StatusInterrupted. The
// command in the container has printed that it was interrupted.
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
	cfg, err := configure(ctx, o)
	if err != nil {
		return err
	}
	place := placed(cfg.engine)
	s, err := readStatuses(ctx, o, place)
	if err != nil {
		return err
	}
	if err := handCredential(ctx, o, cfg, s.kept); err != nil {
		return err
	}
	if err := giveNodeKey(ctx, o, cfg.values); err != nil {
		return err
	}
	if err := pairOwner(ctx, o, s.owned); err != nil {
		return err
	}
	if err := signInEngine(ctx, o, place, s.signedIn); err != nil {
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
		if err := o.Machine.CopyProgram(ctx, stderr, cfg.values[keyImage], "duq-node", node); err != nil {
			return err
		}
		return o.Machine.Run(ctx, nil, stdout, stderr, node, programs.Install,
			"--"+programs.EnvFileFlag, filepath.Join(o.Dir, ".env"))
	})
	if err != nil {
		return err
	}
	if s.owned {
		return o.Screen.Done(closing, "")
	}
	return o.Screen.Done(closing, cfg.channel.Texts.Written)
}

// configured is what configure wrote: the variables of .env, the engine adapter and the installation of the default
// channel.
type configured struct {
	values  map[string]string
	engine  engineadapter.Adapter
	channel *channeladapter.Install
}

// configure writes compose.yaml and .env into the install directory, with what the installation lacks found out and
// the runtime of its engine installed, and returns what it wrote. The two files are replaced one right after the
// other once every question is answered and every value checked: a check that fails, as a name of neither or a
// default channel that does not implement the pairing, ends it before either is written, with an error that names the
// variable.
func configure(ctx context.Context, o Options) (configured, error) {
	existing, err := installed(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return configured{}, err
	}
	c := newConfiguration(existing, o.Env)
	if errors.Is(err, fs.ErrNotExist) {
		if err := refuseTakenProject(ctx, o, c.value(keyProjectName)); err != nil {
			return configured{}, err
		}
	}
	if err := find(ctx, o, c); err != nil {
		return configured{}, err
	}
	setup, err := channelInstall(o.Channels, c.value(keyDefaultChannel))
	if err != nil {
		return configured{}, fmt.Errorf("%s: %w", keyDefaultChannel, err)
	}
	adapter, err := engineAdapter(o.Engines, c.value(keyEngine))
	if err != nil {
		return configured{}, fmt.Errorf("%s: %w", keyEngine, err)
	}
	if err := installRuntime(ctx, o, c, adapter); err != nil {
		return configured{}, err
	}
	text, err := c.text(adapter)
	if err != nil {
		return configured{}, err
	}
	if err := replace(filepath.Join(o.Dir, "compose.yaml"), deploy.Compose); err != nil {
		return configured{}, err
	}
	return configured{values: parseEnv(text), engine: adapter, channel: setup}, replace(filepath.Join(o.Dir, ".env"), text)
}

// statuses is what the stack holds before the installer acts: whether the store of secrets keeps a credential of the
// default channel the platform accepts, whether an owner is paired, and whether the engine is signed in.
type statuses struct {
	kept, owned, signedIn bool
}

// readStatuses brings the database up and reads the statuses, the engine's asked in the service of p that runs it.
func readStatuses(ctx context.Context, o Options, p placement) (statuses, error) {
	var s statuses
	err := o.Screen.Step(ctx, "Database", func(ctx context.Context, stdout, stderr io.Writer) error {
		var err error
		// Docker Compose starts the database for the container of the core, which is asked whether the store of
		// secrets keeps a credential of the default channel the platform accepts and whether an owner is paired, and
		// for the container that runs the engine, which is asked whether it is signed in.
		if s.kept, err = o.Stack.Status(ctx, CoreService, programs.Credential, stdout, stderr); err != nil {
			return err
		}
		if s.owned, err = o.Stack.Status(ctx, CoreService, programs.Pair, stdout, stderr); err != nil {
			return err
		}
		s.signedIn, err = o.Stack.Status(ctx, p.service, programs.Login, stdout, stderr)
		return err
	})
	return s, err
}

// handCredential hands the credential of the default channel of cfg to the store of secrets, unless it keeps one the
// platform accepts.
func handCredential(ctx context.Context, o Options, cfg configured, kept bool) error {
	if kept {
		return nil
	}
	credential, err := askCredential(ctx, o, cfg.channel.Credential, cfg.values)
	if err != nil {
		return err
	}
	return o.Stack.InCore(ctx, credential, programs.Credential)
}

// giveNodeKey gives the core the node's key of values, the variables of the written .env.
func giveNodeKey(ctx context.Context, o Options, values map[string]string) error {
	return o.Stack.InCore(ctx, values[keyNodeKey], programs.Node, "--"+programs.NameFlag, values[keyNodeName])
}

// pairOwner pairs the owner, unless one is paired.
func pairOwner(ctx context.Context, o Options, owned bool) error {
	if owned {
		return nil
	}
	return o.Stack.Dialogue(ctx, CoreService, programs.Pair)
}

// signInEngine signs the engine in, in the service of p that runs it, on the installer's terminal, unless it is
// signed in: the runtime's own sign-in on its own screen, or Duq's question.
func signInEngine(ctx context.Context, o Options, p placement, signedIn bool) error {
	if signedIn {
		return nil
	}
	return o.Stack.Dialogue(ctx, p.service, programs.Login)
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
	for key, n := range map[string]int{keyPassword: 16, keyStoreKey: o.StoreKeySize, keyNodeKey: nodes.KeyDigits / 2} {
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
		return credential.Check(ctx, answer, func(key string) (string, bool) {
			value, ok := values[key]
			return value, ok
		})
	})
}

// replace replaces the file at path whole with content, with the mode 0600 whatever the umask.
func replace(path, content string) error {
	return atomicfile.Write(path, []byte(content), 0o600)
}
