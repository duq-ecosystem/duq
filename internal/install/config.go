package install

import (
	"crypto/rand"
	"encoding/hex"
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

// configuration is what .env is resolved from: the existing .env, the environment, and what the installer found out
// in this run.
type configuration struct {
	existing map[string]string
	env      func(key string) (string, bool)
	found    map[string]string
	example  map[string]string
}

func newConfiguration(existing map[string]string, env func(string) (string, bool)) configuration {
	return configuration{existing: existing, env: env, found: map[string]string{}, example: parseEnv(deploy.EnvExample)}
}

// current returns the value the installation has of key, by the order of preference: the environment first for
// DUQ_IMAGE, so that a run upgrades, and for DUQ_ENGINE, so that a run switches the engine; then the existing .env, then
// the environment. The existing .env of another engine gives no variable of the engine.
func (c configuration) current(key string) (string, bool) {
	value, inEnv := c.env(key)
	if inEnv && (key == keyImage || key == keyEngine) {
		return value, true
	}
	kept, ok := c.existing[key]
	switch key {
	case keyURL, keyRuntime:
		ok = ok && c.value(keyEngine) == c.existing[keyEngine]
	}
	if ok {
		return kept, true
	}
	return value, inEnv
}

// value returns the value of key: what the installer found out, else the current one, else that of .env.example.
func (c configuration) value(key string) string {
	if value, ok := c.found[key]; ok {
		return value
	}
	if value, ok := c.current(key); ok {
		return value
	}
	return c.example[key]
}

// text returns the text of .env: the lines of .env.example, each variable with its value. The variables the installer
// derives are never kept: COMPOSE_PROFILES follows the placement of the engine, DUQ_NODE_CORE_ADDR is DUQ_NODES_PORT
// of the loopback interface, DUQ_ENGINE_RUNTIME for an engine without one is that of .env.example, and DUQ_ENGINE_URL
// is the engine's own without a current one.
func (c configuration) text(adapter engineadapter.Adapter) string {
	derived := map[string]string{keyProfiles: runtimeProfile, keyNodeCoreAddr: loopback + ":" + c.value(keyNodesPort)}
	if !adapter.Runtime {
		derived[keyProfiles], derived[keyRuntime] = "", c.example[keyRuntime]
	}
	if _, ok := c.current(keyURL); !ok {
		derived[keyURL] = adapter.Setup.URL
	}
	var out strings.Builder
	for line := range strings.Lines(deploy.EnvExample) {
		key, _, ok := variable(line)
		if !ok {
			out.WriteString(line)
			continue
		}
		value, ok := derived[key]
		if !ok {
			value = c.value(key)
		}
		out.WriteString(key + "=" + value + "\n")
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
