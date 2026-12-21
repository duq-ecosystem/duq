package install

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// SwitchOptions is what a switch of the engine runs with.
type SwitchOptions struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Engine is the engine to switch to.
	Engine string
	// Home is the home directory of the user.
	Home string
	// Environ is the environment, as KEY=value lines, that the commands of the switch run with.
	Environ []string
	Out     io.Writer
	Err     io.Writer
}

// Switch switches the installation in the install directory to the engine: it writes .env with the engine and the
// variables that follow from it, starts the stack and prints the engine. An installation already on the engine is
// left as it is. The first step that fails ends it.
func Switch(ctx context.Context, o SwitchOptions) error {
	text, changed, err := switched(ctx, o.Dir, o.Engine, o.Home)
	if err != nil {
		return err
	}
	if changed {
		if err := replace(filepath.Join(o.Dir, ".env"), text); err != nil {
			return err
		}
		options := Options{Dir: o.Dir, Environ: o.Environ}
		start, err := starting(o.Dir, o.Engine)
		if err != nil {
			return err
		}
		if err := commands(options, start...)(ctx, o.Out, o.Err); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(o.Out, "Engine: %s\n", o.Engine)
	return err
}

// switched returns the text of the .env of the install directory dir switched to the engine named engine, the runtime
// of which lies in the home directory home, and whether it differs from the engine of the installation. It runs no
// program.
func switched(ctx context.Context, dir, engine, home string) (text string, changed bool, err error) {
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
		path, ok := runtimePath(home, adapter)
		if !ok {
			return "", false, fmt.Errorf("the runtime of %s is not installed at %s: run the install command with %s=%s",
				engine, path, keyEngine, engine)
		}
		env[keyRuntime] = path
	}
	// A switch has no input: the question of the public address, which may be left empty, is answered empty.
	o := Options{Dir: dir, Screen: screen.Plain(strings.NewReader(""), io.Discard, io.Discard), Env: func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}}
	text, err = configure(ctx, o, existing)
	if err != nil {
		return "", false, err
	}
	return text, true, nil
}
