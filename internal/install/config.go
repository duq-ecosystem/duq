package install

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/deploy"
)

// The variables the installer finds out or needs to find out others.
const (
	keyImage    = "DUQ_IMAGE"
	keyPassword = "DUQ_POSTGRES_PASSWORD" //nolint:gosec // G101: the name of a variable, not a credential.
	keyStoreKey = "DUQ_STORE_KEY"
	keyNodeKey  = "DUQ_NODE_KEY"
	keyNodeName = "DUQ_NODE_NAME"
	keyEngine   = "DUQ_ENGINE"
	keyURL      = "DUQ_ENGINE_URL"
	keyRuntime  = "DUQ_ENGINE_RUNTIME"
	// keyProfiles names the Compose profiles of the stack, which the chosen engine and DUQ_PUBLIC_EDGE decide.
	keyProfiles = "COMPOSE_PROFILES"
	// keyPublicURL names the public address of Duq, and keyPublicHost its host, which the installer derives.
	keyPublicURL  = "DUQ_PUBLIC_URL"
	keyPublicHost = "DUQ_PUBLIC_HOST"
	// keyPublicEdge says whether Duq serves its public address itself, and keyPublicPort is the port on 127.0.0.1 a
	// web server of the owner forwards it to.
	keyPublicEdge = "DUQ_PUBLIC_EDGE"
	keyPublicPort = "DUQ_PUBLIC_PORT"
	// keyDefaultChannel names the channel the owner is paired and greeted in.
	keyDefaultChannel = "DUQ_DEFAULT_CHANNEL"
)

// config resolves the value of every variable of .env.example by the order of preference: the existing .env, the
// environment, what the installer finds out, .env.example. COMPOSE_PROFILES is always what the chosen engine and
// DUQ_PUBLIC_EDGE decide, and DUQ_PUBLIC_HOST the host of DUQ_PUBLIC_URL. DUQ_IMAGE prefers the environment, so that a
// second run upgrades; DUQ_ENGINE prefers it too, so that a run switches the engine, and then the existing values of
// the variables of the engine are not used.
type config struct {
	o        Options
	existing map[string]string
	example  map[string]string
	// values holds the values resolved so far.
	values map[string]string
}

// configure returns the text of the new .env, given the variables of the existing one: the lines of .env.example, each
// KEY=value line with its value.
func configure(ctx context.Context, o Options, existing map[string]string) (string, error) {
	c := &config{o: o, existing: existing, example: parseEnv(deploy.EnvExample), values: map[string]string{}}
	var out strings.Builder
	for line := range strings.Lines(deploy.EnvExample) {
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
	if key == keyProfiles {
		return c.profiles(ctx)
	}
	if key == keyPublicHost {
		return c.publicHost(ctx)
	}
	if key == keyPublicEdge {
		return c.publicEdge(ctx)
	}
	return c.preferred(ctx, key)
}

// preferred returns the value of the variable key by the order of preference after the variables the installer
// derives: the existing .env, the environment, what the installer finds out, .env.example.
func (c *config) preferred(ctx context.Context, key string) (string, error) {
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
// is a variable of the engine: the provider's address or the runtime. An empty public address is not kept: it is asked
// for again.
func (c *config) kept(key string) (string, bool) {
	engine, named := c.o.Env(keyEngine)
	if named && engine != c.existing[keyEngine] && slices.Contains([]string{keyURL, keyRuntime}, key) {
		return "", false
	}
	value, ok := c.existing[key]
	if key == keyPublicURL && value == "" {
		return "", false
	}
	return value, ok
}

// finders returns what finds out the value of a variable, by variable.
func (c *config) finders() map[string]func(context.Context) (string, error) {
	return map[string]func(context.Context) (string, error){
		keyPassword:       random(16),
		keyStoreKey:       random(32),
		keyNodeKey:        random(32),
		keyDefaultChannel: c.channel,
		keyEngine:         c.engine,
		keyURL:            c.url,
		keyPublicURL:      c.publicURL,
	}
}

// random returns what generates n random bytes in hexadecimal: the database password, the key of the store and the
// node's key.
func random(n int) func(context.Context) (string, error) {
	return func(context.Context) (string, error) {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		return hex.EncodeToString(b), nil
	}
}

// readEnv returns the variables of the .env file at path, or none when there is no such file.
func readEnv(path string) (map[string]string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the .env of the install directory the owner named.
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
