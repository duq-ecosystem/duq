package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/deploy"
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
	// Engines are the engine adapters by name.
	Engines map[string]engineadapter.Adapter
}

// Switch switches the installation in the install directory to the engine named name: it writes the new configuration
// to .env.next, starts the stack from it, and only once the stack has started renames .env.next over .env and prints
// the engine. When the new stack fails to start, it removes .env.next and restarts the stack from the untouched .env
// on the old engine, joining any rollback error to the first error and printing nothing. An .env that already names
// the engine is left as it is and started from .env.
func Switch(ctx context.Context, o SwitchOptions, name string) error {
	adapter, err := engineadapter.Named(o.Engines, name)
	if err != nil {
		return err
	}
	existing, err := installed(o.Dir)
	if err != nil {
		return err
	}
	if existing[keyEngine] == name {
		if err := start(ctx, o.Stack, envFile, adapter, o.Out, o.Err); err != nil {
			return err
		}
		_, err = fmt.Fprintf(o.Out, "Engine: %s\n", name)
		return err
	}
	oldAdapter, err := engineadapter.Named(o.Engines, existing[keyEngine])
	if err != nil {
		return err
	}
	env := map[string]string{keyEngine: name}
	if adapter.Runtime {
		path, ok := runtimePath(o.Home, adapter)
		if !ok {
			return fmt.Errorf("the runtime of %s is not installed at %s: run the install command with %s=%s",
				name, path, keyEngine, name)
		}
		env[keyRuntime] = path
	}
	c := resolve(existing, func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	})
	next := filepath.Join(o.Dir, nextEnvFile)
	if err := replace(next, deploy.Env(c.variables(adapter))); err != nil {
		return err
	}
	if err := start(ctx, o.Stack, nextEnvFile, adapter, o.Out, o.Err); err != nil {
		return errors.Join(err, os.Remove(next), start(ctx, o.Stack, envFile, oldAdapter, o.Out, o.Err))
	}
	if err := os.Rename(next, filepath.Join(o.Dir, envFile)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(o.Out, "Engine: %s\n", name)
	return err
}
