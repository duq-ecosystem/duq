package install

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq"
)

// The variables the installer finds out or needs to find out others.
const (
	keyImage       = "DUQ_IMAGE"
	keyPassword    = "DUQ_POSTGRES_PASSWORD"  //nolint:gosec // G101: the name of a variable, not a credential.
	keyToken       = "DUQ_TELEGRAM_BOT_TOKEN" //nolint:gosec // G101: the name of a variable, not a credential.
	keyAPIURL      = "DUQ_TELEGRAM_API_URL"
	keyOwner       = "DUQ_TELEGRAM_OWNER_ID"
	keyPollTimeout = "DUQ_TELEGRAM_POLL_TIMEOUT"
	keyEngine      = "DUQ_ENGINE"
	keyModel       = "DUQ_ENGINE_MODEL"
	keyURL         = "DUQ_ENGINE_URL"
	keyRuntime     = "DUQ_ENGINE_RUNTIME"
)

// config resolves the value of every variable of .env.example by the order of preference: the existing .env, the
// environment, what the installer finds out, .env.example. DUQ_IMAGE prefers the environment, so that a second run
// upgrades; DUQ_ENGINE prefers it too, so that a run switches the engine, and then the existing values of the
// variables of the engine are not used.
type config struct {
	o Options
	// answers reads the answers from o.In.
	answers  *bufio.Reader
	existing map[string]string
	example  map[string]string
	// values holds the values resolved so far.
	values map[string]string
}

// configure returns the text of the new .env: the lines of .env.example, each KEY=value line with its value.
func configure(ctx context.Context, o Options) (string, error) {
	existing, err := readEnv(filepath.Join(o.Dir, ".env"))
	if err != nil {
		return "", err
	}
	c := &config{o: o, answers: bufio.NewReader(o.In), existing: existing, example: parseEnv(duq.EnvExample), values: map[string]string{}}
	var out strings.Builder
	for line := range strings.Lines(duq.EnvExample) {
		key, _, isVariable := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		if !isVariable || strings.HasPrefix(line, "#") {
			out.WriteString(line)
			continue
		}
		value, err := c.value(ctx, key)
		if err != nil {
			return "", err
		}
		out.WriteString(key + "=" + value + "\n")
	}
	return out.String(), nil
}

// value returns the value of the variable key, resolving it on first use.
func (c *config) value(ctx context.Context, key string) (string, error) {
	if value, ok := c.values[key]; ok {
		return value, nil
	}
	value, err := c.resolve(ctx, key)
	if err != nil {
		return "", err
	}
	c.values[key] = value
	return value, nil
}

func (c *config) resolve(ctx context.Context, key string) (string, error) {
	if value, ok := c.o.Env(key); ok && (key == keyImage || key == keyEngine) {
		return value, nil
	}
	if key == keyRuntime {
		return c.runtime(ctx)
	}
	if value, ok := c.kept(key); ok {
		return value, nil
	}
	if value, ok := c.o.Env(key); ok {
		return value, nil
	}
	if find, ok := c.finders()[key]; ok {
		return find(ctx)
	}
	return c.example[key], nil
}

// kept returns the value of the variable key in the existing .env, unless the environment switches the engine and key
// is a variable of the engine: the model, the provider's address or the runtime.
func (c *config) kept(key string) (string, bool) {
	engine, named := c.o.Env(keyEngine)
	if named && engine != c.existing[keyEngine] && slices.Contains([]string{keyModel, keyURL, keyRuntime}, key) {
		return "", false
	}
	value, ok := c.existing[key]
	return value, ok
}

// finders returns what finds out the value of a variable, by variable.
func (c *config) finders() map[string]func(context.Context) (string, error) {
	return map[string]func(context.Context) (string, error){
		keyPassword: password,
		keyToken:    c.token,
		keyOwner:    c.owner,
		keyEngine:   c.engine,
		keyModel:    c.model,
		keyURL:      c.url,
	}
}

// password returns 16 random bytes in hexadecimal.
func password(context.Context) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// readEnv returns the variables of the .env file at path, or none when there is no such file.
func readEnv(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return parseEnv(string(data)), nil
}

// parseEnv returns the variables of the KEY=value lines of text; other lines are comments or empty.
func parseEnv(text string) map[string]string {
	vars := map[string]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			vars[key] = value
		}
	}
	return vars
}
