package install_test

import (
	"context"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// call is one command the installer ran on the stack: its kind, its arguments, and its standard input when it was
// given one.
type call struct {
	kind  string
	args  string
	stdin string
}

// stack is the stack of an installation in memory: it records the commands, answers a status command with the exit
// status of its words, and the runtime's installer leaves an executable file at the path of runtimePath.
type stack struct {
	calls []call
	// status is the exit status of the command whose arguments end with the key; 0 for any other.
	status      map[string]install.ExitError
	runtimePath string
}

func (s *stack) Compose(_ context.Context, args []string, _, _ io.Writer) error {
	joined := strings.Join(args, " ")
	s.calls = append(s.calls, call{kind: "compose", args: joined})
	for words, status := range s.status {
		if strings.HasSuffix(joined, words) {
			return status
		}
	}
	return nil
}

func (s *stack) InCore(_ context.Context, stdin string, args ...string) error {
	s.calls = append(s.calls, call{kind: "core", args: strings.Join(args, " "), stdin: stdin})
	return nil
}

func (s *stack) Shell(_ context.Context, command string, _, _ io.Writer) error {
	s.calls = append(s.calls, call{kind: "shell", args: command})
	if err := os.MkdirAll(filepath.Dir(s.runtimePath), 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.runtimePath, nil, 0o700) //nolint:gosec // G306: the runtime is executable.
}

func (s *stack) Program(_ context.Context, _ []string, _, _ io.Writer, path string, args ...string) error {
	s.calls = append(s.calls, call{kind: "program", args: path + " " + strings.Join(args, " ")})
	return nil
}

// The engine adapters of the tests: one with a runtime and one of a provider.
const (
	withRuntime = "vendor"
	provider    = "provider"
	providerURL = "https://provider.example"
)

// engines returns the engine adapters of the tests.
func engines() map[string]engineadapter.Adapter {
	return map[string]engineadapter.Adapter{
		withRuntime: {Runtime: true, Setup: engineadapter.Setup{Description: "a vendor's runtime", Install: "install the runtime",
			Executable: ".local/bin/vendor"}},
		provider: {Setup: engineadapter.Setup{Description: "a model provider", URL: providerURL}},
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
				Check: func(_ context.Context, answer string, _ func(context.Context, string) (string, error), _ http.RoundTripper) (string, bool, error) {
					if answer != "abc" {
						return "refused", true, nil
					}
					return "", false, nil
				}}}},
		"mute": {},
	}
}

// installer returns the options of an installation into a new install directory whose .env holds existing, when it
// is not nil, on a plain screen that reads answers and prints into out, with the environment env.
func installer(t *testing.T, existing, env map[string]string, answers string, out io.Writer) (install.Options, *stack) {
	t.Helper()
	o := install.Options{
		Dir: t.TempDir(), Home: t.TempDir(), Out: out, Err: out,
		Env: func(key string) (string, bool) {
			value, ok := env[key]
			return value, ok
		},
		Screen:   screen.NewPlain(strings.NewReader(answers), out, out),
		Engines:  engines(),
		Channels: channels(),
		Check: func(ctx context.Context, c channeladapter.Credential, answer string, value func(context.Context, string) (string, error)) (string, error) {
			reason, _, err := c.Check(ctx, answer, value, nil)
			return reason, err
		},
	}
	s := &stack{runtimePath: filepath.Join(o.Home, engines()[withRuntime].Setup.Executable)}
	o.Stack = s
	if existing != nil {
		writeEnv(t, o.Dir, existing)
	}
	return o, s
}

// installation returns the variables of an installation on the engine named engine, paired in chat, whose other
// variables differ from .env.example.
func installation(engine string) map[string]string {
	values := parse(deploy.EnvExample)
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
	var text strings.Builder
	for line := range strings.Lines(deploy.EnvExample) {
		key, _, isVariable := strings.Cut(line, "=")
		if !isVariable || strings.HasPrefix(line, "#") {
			text.WriteString(line)
			continue
		}
		text.WriteString(key + "=" + values[key] + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// env returns the variables of the .env of dir.
func env(t *testing.T, dir string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".env")) //nolint:gosec // G304: a file of the test's own directory.
	if err != nil {
		t.Fatal(err)
	}
	return parse(string(data))
}

// parse returns the variables of the KEY=value lines of text.
func parse(text string) map[string]string {
	vars := map[string]string{}
	for line := range strings.Lines(text) {
		if key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "="); ok && !strings.HasPrefix(line, "#") {
			vars[key] = value
		}
	}
	return vars
}

// with returns values with the variables of changes.
func with(values map[string]string, changes ...string) map[string]string {
	values = maps.Clone(values)
	for i := 0; i+1 < len(changes); i += 2 {
		values[changes[i]] = changes[i+1]
	}
	return values
}
