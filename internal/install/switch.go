package install

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// SwitchOptions is what a switch runs with.
type SwitchOptions struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Out and Err receive what the stack prints and the engine the installation is on.
	Out, Err io.Writer
	// Home is the home directory of the installing user, where the runtime of an engine is installed.
	Home  string
	Stack Stack
	// Engines and Channels are the engine and channel adapters by name.
	Engines  map[string]engineadapter.Adapter
	Channels map[string]channeladapter.Adapter
}

// Switch switches the installation in the install directory to the engine named name: it writes .env with the engine
// and the variables that follow from it, starts the stack and prints the engine. An installation already on the engine
// is left as it is. It asks nothing; a check that fails ends it before .env is written, and a stack that does not
// start ends it after.
func Switch(ctx context.Context, o SwitchOptions, name string) error {
	adapter, err := engineAdapter(o.Engines, name)
	if err != nil {
		return err
	}
	existing, err := installed(o.Dir)
	if err != nil {
		return err
	}
	if existing[keyEngine] != name {
		env := map[string]string{keyEngine: name}
		place := placed(adapter)
		if place.runtime {
			path, ok := runtimePath(o.Home, adapter)
			if !ok {
				return fmt.Errorf("the runtime of %s is not installed at %s: run the install command with %s=%s",
					name, path, keyEngine, name)
			}
			env[keyRuntime] = path
		}
		c := newConfiguration(existing, func(key string) (string, bool) {
			value, ok := env[key]
			return value, ok
		})
		text, err := c.text(o.Engines, o.Channels)
		if err != nil {
			return err
		}
		if err := replace(filepath.Join(o.Dir, ".env"), text); err != nil {
			return err
		}
		if err := start(ctx, o.Stack, place, o.Out, o.Err); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(o.Out, "Engine: %s\n", name)
	return err
}
