package install

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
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

// noRuntime is the path of the runtime's executable for an engine adapter without a runtime.
const noRuntime = "/dev/null"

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
// the environment. The existing .env of another engine gives no variable of the engine, and an empty public address
// is not kept: it is asked for again.
func (c configuration) current(key string) (string, bool) {
	value, inEnv := c.env(key)
	if inEnv && (key == keyImage || key == keyEngine) {
		return value, true
	}
	kept, ok := c.existing[key]
	switch key {
	case keyURL, keyRuntime:
		ok = ok && c.value(keyEngine) == c.existing[keyEngine]
	case keyPublicURL:
		ok = ok && kept != ""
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
// derives are never kept: COMPOSE_PROFILES follows the placement of the engine and DUQ_PUBLIC_EDGE, DUQ_PUBLIC_HOST is
// the host of DUQ_PUBLIC_URL, DUQ_NODE_CORE_ADDR is DUQ_NODES_PORT of the loopback interface, DUQ_PUBLIC_EDGE is false without an address, DUQ_ENGINE_RUNTIME is noRuntime for an
// engine without one, and DUQ_ENGINE_URL is the engine's own without a current one.
func (c configuration) text(engines map[string]engineadapter.Adapter, channels map[string]channeladapter.Adapter) (string, error) {
	adapter, err := engineAdapter(engines, c.value(keyEngine))
	if err != nil {
		return "", fmt.Errorf("%s: %w", keyEngine, err)
	}
	if _, err := channelInstall(channels, c.value(keyDefaultChannel)); err != nil {
		return "", fmt.Errorf("%s: %w", keyDefaultChannel, err)
	}
	place := placed(adapter)
	address, edge := c.value(keyPublicURL), "false"
	if address != "" {
		edge = c.value(keyPublicEdge)
	}
	if edge != "true" && edge != "false" {
		return "", fmt.Errorf("%s: not true or false: %q", keyPublicEdge, edge)
	}
	host, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("%s: %w", keyPublicURL, err)
	}
	derived := map[string]string{keyPublicEdge: edge, keyPublicHost: host.Host, keyProfiles: place.profiles(edge == "true"),
		keyNodeCoreAddr: loopback + ":" + c.value(keyNodesPort)}
	if !place.runtime {
		derived[keyRuntime] = noRuntime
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
	return out.String(), nil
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
