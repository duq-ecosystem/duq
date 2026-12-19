package install

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
)

// switched returns the text of the .env of the install directory dir switched to the engine named engine, the runtime
// of which lies in the home directory home, and whether it differs from the engine of the installation. It runs no
// program.
func switched(dir, engine, home string) (text string, changed bool, err error) {
	adapter, err := registry.Get(engine)
	if err != nil {
		return "", false, fmt.Errorf("unknown engine %q: one of %s", engine, strings.Join(registry.Names(), ", "))
	}
	existing, err := installed(dir)
	if err != nil {
		return "", false, err
	}
	if existing[keyEngine] == engine {
		return "", false, nil
	}
	env := map[string]string{keyEngine: engine}
	if adapter.Runtime {
		path := filepath.Join(home, adapter.Setup.Executable)
		if !executable(path) {
			return "", false, fmt.Errorf("the runtime of %s is not installed at %s: run the install command with %s=%s",
				engine, path, keyEngine, engine)
		}
		env[keyRuntime] = path
	}
	o := Options{Dir: dir, Env: func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}}
	text, err = configure(context.Background(), o, existing)
	if err != nil {
		return "", false, err
	}
	return text, true, nil
}
