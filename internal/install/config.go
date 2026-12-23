package install

import (
	"crypto/rand"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"strings"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/deploy"
)

// The variables the installer finds out or derives.
const (
	keyImage    = "DUQ_IMAGE"
	keyPassword = "DUQ_POSTGRES_PASSWORD" //nolint:gosec // G101: the name of a variable, not a credential.
	keyStoreKey = "DUQ_STORE_KEY"
	keyNodeKey  = "DUQ_NODE_KEY"
	keyNodeName = "DUQ_NODE_NAME"
	keyHTTPPort = "DUQ_HTTP_PORT"
	// keyNodesPort names the core's node port on the server, and keyNodeCoreAddr the address the server's node dials,
	// which the installer derives from it.
	keyNodesPort    = "DUQ_NODES_PORT"
	keyNodeCoreAddr = "DUQ_NODE_CORE_ADDR"
	keyEngine       = "DUQ_ENGINE"
	keyURL          = "DUQ_ENGINE_URL"
	keyRuntime      = "DUQ_ENGINE_RUNTIME"
	// keyProfiles names the Compose profiles of the stack, which the chosen engine decides.
	keyProfiles = "COMPOSE_PROFILES"
	// keyDefaultChannel names the channel the owner is paired and greeted in.
	keyDefaultChannel = "DUQ_DEFAULT_CHANNEL"
)

// loopback is the address of the machine's loopback interface, and Local the start of an HTTP address on it, before
// its port.
const (
	loopback = "127.0.0.1"
	Local    = "http://" + loopback + ":" // NOSONAR: the loopback address of the core's own port on this host, which no TLS guards.
)

// configuration is the variables of .env by name: example holds those of .env.example, and values those the
// installation has a value of, the ones the installer found out in this run among them.
type configuration struct {
	example, values map[string]string
}

// resolve returns the configuration of the installation whose .env holds existing, in a run whose environment is env.
// The installation has of a variable, by the order of preference: the value of the environment first for DUQ_IMAGE,
// so that a run upgrades, and for DUQ_ENGINE, so that a run switches the engine; then that of the existing .env, then
// that of the environment. The existing .env of another engine gives no variable of the engine.
func resolve(existing map[string]string, env func(string) (string, bool)) configuration {
	current := func(key string) (string, bool) {
		value, inEnv := env(key)
		if kept, ok := existing[key]; ok && (!inEnv || key != keyImage && key != keyEngine) {
			return kept, true
		}
		return value, inEnv
	}
	engine, _ := current(keyEngine)
	if kept, ok := existing[keyEngine]; !ok || kept != engine {
		existing = maps.Clone(existing)
		delete(existing, keyURL)
		delete(existing, keyRuntime)
	}
	c := configuration{example: parseEnv(deploy.EnvExample), values: map[string]string{}}
	for key := range c.example {
		if value, ok := current(key); ok {
			c.values[key] = value
		}
	}
	return c
}

// value returns the value of key: the one the installation has, else that of .env.example.
func (c configuration) value(key string) string {
	if value, ok := c.values[key]; ok {
		return value
	}
	return c.example[key]
}

// variables returns every variable of .env with its value on the engine of adapter. The variables the installer
// derives are never kept: COMPOSE_PROFILES follows the placement of the engine, DUQ_NODE_CORE_ADDR is DUQ_NODES_PORT
// of the loopback interface, DUQ_ENGINE_RUNTIME for an engine without one is that of .env.example, and DUQ_ENGINE_URL
// is the engine's own when the installation has none.
func (c configuration) variables(adapter engineadapter.Adapter) map[string]string {
	vars := maps.Clone(c.example)
	maps.Copy(vars, c.values)
	vars[keyProfiles], vars[keyNodeCoreAddr] = runtimeProfile, loopback+":"+vars[keyNodesPort]
	if !adapter.Runtime {
		vars[keyProfiles], vars[keyRuntime] = "", c.example[keyRuntime]
	}
	if _, ok := c.values[keyURL]; !ok {
		vars[keyURL] = adapter.Setup.URL
	}
	return vars
}

// envText returns the text of .env: the lines of .env.example, each variable with its value of vars.
func envText(vars map[string]string) string {
	var out strings.Builder
	for line := range strings.Lines(deploy.EnvExample) {
		if key, _, ok := variable(line); ok {
			line = key + "=" + vars[key] + "\n"
		}
		out.WriteString(line)
	}
	return out.String()
}

// random returns n random bytes in hexadecimal: the database password, the key of the store and the node's key.
func random(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// installed returns the variables of the .env of the install directory dir.
func installed(dir string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, ".env")) //nolint:gosec // G304: the .env of the install directory the owner named.
	return parseEnv(string(data)), err
}

// parseEnv returns the variables of the lines of text.
func parseEnv(text string) map[string]string {
	vars := map[string]string{}
	for line := range strings.Lines(text) {
		if key, value, ok := variable(line); ok {
			vars[key] = value
		}
	}
	return vars
}

// variable returns the key and the value of a KEY=value line of .env; other lines are comments or empty.
func variable(line string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(strings.TrimSuffix(line, "\n"), "=")
	return key, value, ok && !strings.HasPrefix(line, "#")
}
