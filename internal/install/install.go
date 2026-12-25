// Package install is the application that sets Duq up on the machine it runs on, upgrades it, switches its engine and
// deploys a commit: it writes the configuration into the install directory, signs the engine in, starts the stack and
// installs the node. It reaches the terminal through Screen, Docker Compose and the installed core through Stack,
// and the host's programs and Docker's images through Machine.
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

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// Options is what an installation runs with.
type Options struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Env looks a variable up in the environment.
	Env func(string) (string, bool)
	// Home is the home directory of the installing user.
	Home string
	// Terminal says whether the installer runs on a terminal, where its owner answers: only there does it ask a system
	// outside Duq, and a dialogue of the stack is given one.
	Terminal bool
	Screen   Screen
	Stack    Stack
	Machine  Machine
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
// hands the default channel's credential to the store of secrets when it keeps none, or on a terminal none the
// platform accepts, gives the core the node's key, pairs the owner when there is none, signs the engine in when it is
// signed out, starts the stack and installs the node. A command that fails ends it.
func Run(ctx context.Context, o Options) error {
	if err := o.Screen.Header(); err != nil {
		return err
	}
	cfg, err := configure(ctx, o)
	if err != nil {
		return err
	}
	var s statuses
	err = o.Screen.Step(ctx, "Database", func(ctx context.Context, stdout, stderr io.Writer) (err error) {
		s, err = readStatuses(ctx, o.Stack, cfg.engine, o.Terminal, stdout, stderr)
		return err
	})
	if err != nil {
		return err
	}
	if err := handCredential(ctx, o, cfg, s.kept); err != nil {
		return err
	}
	if err := giveNestKey(ctx, o, cfg.values, cfg.legacyNode); err != nil {
		return err
	}
	if err := pairOwner(ctx, o, s.owned); err != nil {
		return err
	}
	if err := signInEngine(ctx, o, engineService(cfg.engine), s.signedIn); err != nil {
		return err
	}
	err = o.Screen.Step(ctx, "Starting Duq", func(ctx context.Context, stdout, stderr io.Writer) error {
		return start(ctx, o.Stack, envFile, cfg.engine, stdout, stderr)
	})
	if err != nil {
		return err
	}
	err = o.Screen.Step(ctx, "Nest", func(ctx context.Context, stdout, stderr io.Writer) error {
		return o.Machine.Run(ctx, nil, stdout, stderr, filepath.Join(o.Dir, "duq"), programs.Nest, programs.Install,
			"--"+programs.EnvFileFlag, filepath.Join(o.Dir, envFile))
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
	values     map[string]string
	engine     engineadapter.Adapter
	channel    *channeladapter.Install
	legacyNode string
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
	c := resolve(existing, o.Env)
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
	adapter, err := engineadapter.Named(o.Engines, c.value(keyEngine))
	if err != nil {
		return configured{}, fmt.Errorf("%s: %w", keyEngine, err)
	}
	if err := installRuntime(ctx, o, c, adapter); err != nil {
		return configured{}, err
	}
	if err := replace(filepath.Join(o.Dir, "compose.yaml"), deploy.Compose); err != nil {
		return configured{}, err
	}
	values := c.variables(adapter)
	return configured{values: values, engine: adapter, channel: setup, legacyNode: existing["DUQ_NODE_NAME"]}, replace(filepath.Join(o.Dir, ".env"), deploy.Env(values))
}

// statuses is what the installer need not do: kept, a credential of the default channel need not be handed; owned, an
// owner need not be paired; signedIn, the engine need not be signed in.
type statuses struct {
	kept, owned, signedIn bool
}

// readStatuses brings the database up and reads the statuses of the stack on the engine of adapter: Docker Compose
// starts the database for the container of the core and for the container that runs the engine. On a terminal, the
// one place where the installer asks a system outside Duq of what is kept, the credential and the sign-in are asked
// with --accepted: the core asks the channel's platform, and the engine's adapter its runtime or its provider.
// Without a terminal they are asked with --status, the facts Duq itself keeps, and the sign-in of an engine whose
// adapter keeps none is neither asked nor run. Whether an owner is paired is a fact of the database in both.
func readStatuses(ctx context.Context, stack Stack, adapter engineadapter.Adapter, terminal bool, stdout, stderr io.Writer) (s statuses, err error) {
	flag := programs.StatusFlag
	if terminal {
		flag = programs.AcceptedFlag
	}
	if s.kept, err = stack.Status(ctx, CoreService, programs.Credential, flag, stdout, stderr); err != nil {
		return s, err
	}
	if s.owned, err = stack.Status(ctx, CoreService, programs.Pair, programs.StatusFlag, stdout, stderr); err != nil {
		return s, err
	}
	if !terminal && !adapter.Credentials {
		s.signedIn = true
		return s, nil
	}
	s.signedIn, err = stack.Status(ctx, engineService(adapter), programs.Login, flag, stdout, stderr)
	return s, err
}

// handCredential hands the credential of the default channel of cfg to the store of secrets, unless kept, its status
// of the step Database, is yes.
func handCredential(ctx context.Context, o Options, cfg configured, kept bool) error {
	if kept {
		return nil
	}
	credential, err := askCredential(ctx, o, cfg.channel.Credential, cfg.values)
	if err != nil {
		return err
	}
	_, err = o.Stack.InCore(ctx, credential, programs.Credential)
	return err
}

// giveNestKey gives the core the nest's key of values, retires any legacy server node, receives the core's TLS SPKI
// pin, and updates .env when set.
func giveNestKey(ctx context.Context, o Options, values map[string]string, legacyNode string) error {
	pin, err := o.Stack.InCore(ctx, values[keyNestKey], programs.Nest, "--"+programs.KeyFlag, "--"+programs.TLSPinFlag)
	if err != nil {
		return err
	}
	if legacyNode != "" {
		_, _ = o.Stack.InCore(ctx, "", programs.Node, "--"+programs.RemoveFlag, "--"+programs.NameFlag, legacyNode) //nolint:errcheck // best-effort retirement of legacy server node
	}
	if pin == "" || pin == values[keyNodeTLSPin] {
		return nil
	}
	values[keyNodeTLSPin] = pin
	return replace(filepath.Join(o.Dir, envFile), deploy.Env(values))
}

// pairOwner pairs the owner, unless one is paired.
func pairOwner(ctx context.Context, o Options, owned bool) error {
	if owned {
		return nil
	}
	return o.Stack.Dialogue(ctx, o.Terminal, CoreService, programs.Pair)
}

// signInEngine signs the engine in, in the service that runs it, on the installer's terminal, unless it is signed in:
// the runtime's own sign-in on its own screen, or Duq's question.
func signInEngine(ctx context.Context, o Options, service string, signedIn bool) error {
	if signedIn {
		return nil
	}
	return o.Stack.Dialogue(ctx, o.Terminal, service, programs.Login)
}

// find finds out what the configuration c lacks, in the order of .env.example: it asks for the default channel among
// the channels that implement the pairing and for the engine, and generates the database
// password, the key of the store and the node's key.
func find(ctx context.Context, o Options, c configuration) error {
	if _, ok := c.values[keyDefaultChannel]; !ok {
		name, err := choose(ctx, o.Screen, "Channel", o.Channels, func(a channeladapter.Adapter) (string, bool) {
			if a.Install == nil {
				return "", false
			}
			return a.Install.Description, true
		})
		if err != nil {
			return err
		}
		c.values[keyDefaultChannel] = name
	}
	if _, ok := c.values[keyEngine]; !ok {
		name, err := choose(ctx, o.Screen, "Engine", o.Engines, func(a engineadapter.Adapter) (string, bool) {
			return a.Setup.Description, true
		})
		if err != nil {
			return err
		}
		c.values[keyEngine] = name
	}
	for key, n := range map[string]int{keyPassword: 16, keyStoreKey: o.StoreKeySize, keyNestKey: nest.KeyDigits / 2} {
		if _, ok := c.values[key]; !ok {
			c.values[key] = random(n)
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
	question := Question{Title: credential.Title, Description: credential.Description, Prompt: credential.Prompt,
		Accepted: credential.Title}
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
