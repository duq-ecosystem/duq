package install_test

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// call is one command the installer ran on the stack: its kind, its env file when it is a compose call, its arguments,
// its standard input when it was given one, and whether it was a dialogue given a terminal.
type call struct {
	kind     string
	envFile  string
	args     string
	stdin    string
	terminal bool
}

// stack is the stack of an installation in memory: it records the commands, a status under the flag it was asked
// with, answers ls with the lines of projects, a status with no for the commands of no, ends a command with the errors of failed, and the runtime's installer
// leaves an executable file at the path of runtimePath.
type stack struct {
	t     *testing.T
	calls []call
	// projects are the names of the machine's Compose projects.
	projects []string
	// no are the commands whose status is no; failed are the errors of a command by its kind and name, as "status
	// login", "dialogue pair" or "compose up".
	no          []string
	failed      map[string]error
	runtimePath string
	// copyStderr is what a copy of a program writes to its standard error.
	copyStderr string
	// image are the files of the program directory of the image, by name.
	image   map[string][]byte
	nodePin string
}

func (s *stack) Compose(_ context.Context, envFile string, args []string, stdout, _ io.Writer) error {
	s.calls = append(s.calls, call{kind: "compose", envFile: envFile, args: strings.Join(args, " ")})
	if args[0] != "ls" {
		if err := s.failed["compose "+envFile+" "+args[0]]; err != nil {
			return err
		}
		return s.failed["compose "+args[0]]
	}
	for _, name := range s.projects {
		if _, err := io.WriteString(stdout, name+"\n"); err != nil {
			return err
		}
	}
	return nil
}

func (s *stack) Status(_ context.Context, service, command, flag string, _, _ io.Writer) (bool, error) {
	s.calls = append(s.calls, call{kind: flag, args: service + " " + command})
	if err := s.failed[flag+" "+command]; err != nil {
		return false, err
	}
	return !slices.Contains(s.no, command), nil
}

func (s *stack) Dialogue(_ context.Context, terminal bool, service, command string) error {
	s.calls = append(s.calls, call{kind: "dialogue", args: service + " " + command, terminal: terminal})
	return s.failed["dialogue "+command]
}

func (s *stack) InCore(_ context.Context, stdin string, args ...string) (string, error) {
	s.calls = append(s.calls, call{kind: "core", args: strings.Join(args, " "), stdin: stdin})
	if len(args) > 0 {
		if err := s.failed["core "+args[0]]; err != nil {
			return "", err
		}
		if args[0] == "node" && s.nodePin != "" {
			return s.nodePin, nil
		}
	}
	return "", nil
}

// Run records the program; sh -c is the runtime's installer, recorded as a shell command with HOME of env.
func (s *stack) Run(_ context.Context, env []string, _, _ io.Writer, program string, args ...string) error {
	if program != "sh" {
		s.calls = append(s.calls, call{kind: "program", args: program + " " + strings.Join(args, " ")})
		return nil
	}
	s.calls = append(s.calls, call{kind: "shell", args: args[1], stdin: strings.Join(env, " ")})
	if err := os.MkdirAll(filepath.Dir(s.runtimePath), 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.runtimePath, nil, 0o700) //nolint:gosec // G306: the runtime is executable.
}

func (s *stack) Pull(context.Context, string) error { return nil }

// CopyProgram records the copy, writes copyStderr to stderr, as Docker writes what it reports there, and writes the
// program of image to path.
func (s *stack) CopyProgram(_ context.Context, stderr io.Writer, image, name, path string) error {
	s.calls = append(s.calls, call{kind: "copy", args: image + " " + name + " " + path})
	if _, err := io.WriteString(stderr, s.copyStderr); err != nil {
		return err
	}
	content, ok := s.image[name]
	if !ok {
		return s.failed["copy "+name]
	}
	return os.WriteFile(path, content, 0o600)
}

// Version fails the test: an installation asks no version.
func (s *stack) Version(_ context.Context, port, path string) (string, error) {
	s.t.Errorf("the installer asked the version of %s at the port %s; an installation asks none", path, port)
	return "", errors.ErrUnsupported
}

// The engine adapters of the tests: one with a runtime and one of a provider, which keep what their sign-in obtains,
// and the name of one with a runtime that keeps nothing of its sign-in.
const (
	withRuntime = "vendor"
	provider    = "provider"
	keepsNone   = "bare"
	providerURL = "https://provider.example"
)

// engines returns the engine adapters of the tests that keep what their sign-in obtains; a test of the third adds it
// under keepsNone, as the adapter with a runtime without the declaration.
func engines() map[string]engineadapter.Adapter {
	return map[string]engineadapter.Adapter{
		withRuntime: {Runtime: true, Credentials: true, Setup: engineadapter.Setup{Description: "a vendor's runtime",
			Install: "install the runtime", Executable: ".local/bin/vendor"}},
		provider: {Credentials: true, Setup: engineadapter.Setup{Description: "a model provider", URL: providerURL}},
	}
}

// The channel of the tests, which implements the pairing, and its credential, in DUQ_TEST_CREDENTIAL, which its check
// accepts as abc.
const (
	chat       = "chat"
	credential = "DUQ_TEST_CREDENTIAL" //nolint:gosec // G101: the name of a variable, not a credential.
	written    = "It has written to you in the chat."
)

// channels returns the channel adapters of the tests: chat, and one that does not implement the pairing.
func channels() map[string]channeladapter.Adapter {
	return map[string]channeladapter.Adapter{
		chat: {Install: &channeladapter.Install{Description: "a chat", Texts: channeladapter.Texts{Written: written},
			Credential: channeladapter.Credential{Variable: credential, Title: "Chat token", Prompt: "Chat token: ",
				Check: func(_ context.Context, answer string, _ func(string) (string, bool)) (string, error) {
					if answer != "abc" {
						return "refused", nil
					}
					return "", nil
				}}}},
		"mute": {},
	}
}

// installer returns the options of an installation into a new install directory whose .env holds existing, when it
// is not nil, on a plain screen that reads answers and prints into out, with the environment env.
func installer(t *testing.T, existing, env map[string]string, answers string, out io.Writer) (install.Options, *stack) {
	t.Helper()
	o := install.Options{
		Dir: t.TempDir(), Home: t.TempDir(),
		Env: func(key string) (string, bool) {
			value, ok := env[key]
			return value, ok
		},
		Screen:       screen.NewPlain(strings.NewReader(answers), out, out),
		Engines:      engines(),
		Channels:     channels(),
		StoreKeySize: 24,
	}
	s := &stack{t: t, runtimePath: filepath.Join(o.Home, engines()[withRuntime].Setup.Executable)}
	o.Stack, o.Machine = s, s
	if existing != nil {
		writeEnv(t, o.Dir, existing)
	}
	return o, s
}

// installation returns the variables of an installation on the engine named engine, paired in chat, whose other
// variables differ from .env.example.
func installation(engine string) map[string]string {
	values := deploy.Variables(deploy.EnvExample)
	values["DUQ_DEFAULT_CHANNEL"] = chat
	values["DUQ_POSTGRES_PASSWORD"] = "password"
	values["DUQ_STORE_KEY"] = strings.Repeat("0123456789abcdef", 4)
	values["DUQ_NODE_KEY"] = strings.Repeat("fedcba9876543210", 4)
	values["DUQ_HTTP_PORT"] = "8081"
	values["DUQ_ENGINE"] = engine
	values["DUQ_ENGINE_URL"] = ""
	values["DUQ_ENGINE_RUNTIME"] = "/dev/null"
	values["COMPOSE_PROFILES"] = ""
	return values
}

// writeEnv writes values into the .env of dir, in the lines of .env.example.
func writeEnv(t *testing.T, dir string, values map[string]string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(deploy.Env(values)), 0o600); err != nil {
		t.Fatalf("WriteFile(.env) = %v; want nil", err)
	}
}

// env returns the variables of the .env of dir.
func env(t *testing.T, dir string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".env")) //nolint:gosec // G304: a file of the test's own directory.
	if err != nil {
		t.Fatalf("ReadFile(.env) = %v; want the variables", err)
	}
	return deploy.Variables(string(data))
}

// with returns values with the variables of changes.
func with(values map[string]string, changes ...string) map[string]string {
	values = maps.Clone(values)
	for i := 0; i+1 < len(changes); i += 2 {
		values[changes[i]] = changes[i+1]
	}
	return values
}

// withoutKeptSignIn adds to engines the adapter keepsNone: the one with a runtime, keeping nothing of its sign-in.
func withoutKeptSignIn(engines map[string]engineadapter.Adapter) {
	adapter := engines[withRuntime]
	adapter.Credentials = false
	engines[keepsNone] = adapter
}
