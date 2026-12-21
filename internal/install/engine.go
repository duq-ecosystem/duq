package install

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// engine offers the engine adapters, each with its description, and returns the chosen one's name.
func (c *config) engine(ctx context.Context) (string, error) {
	var options []screen.Option
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			return "", err
		}
		options = append(options, screen.Option{Name: name, Description: adapter.Setup.Description})
	}
	return c.o.Screen.Choose(ctx, "Engine", options)
}

// url returns the address of the model provider the chosen engine adapter names.
func (c *config) url(ctx context.Context) (string, error) {
	adapter, err := c.adapter(ctx)
	if err != nil {
		return "", err
	}
	return adapter.Setup.URL, nil
}

// adapter returns the chosen engine adapter.
func (c *config) adapter(ctx context.Context) (engineadapter.Adapter, error) {
	name, err := c.value(ctx, keyEngine)
	if err != nil {
		return engineadapter.Adapter{}, err
	}
	return engineAdapter(name)
}

// engineAdapter returns the engine adapter named name; an unknown name is an error that names DUQ_ENGINE.
func engineAdapter(name string) (engineadapter.Adapter, error) {
	adapter, err := registry.Get(name)
	if err != nil {
		return engineadapter.Adapter{}, fmt.Errorf("%s: %w", keyEngine, err)
	}
	return adapter, nil
}

// profiles returns the Compose profiles of the stack, joined by a comma: runtime for an adapter with a runtime, which
// runs in the service engine, and edge when Duq serves its public address itself.
func (c *config) profiles(ctx context.Context) (string, error) {
	adapter, err := c.adapter(ctx)
	if err != nil {
		return "", err
	}
	var profiles []string
	if adapter.Runtime {
		profiles = append(profiles, "runtime")
	}
	edge, err := c.value(ctx, keyPublicEdge)
	if err != nil {
		return "", err
	}
	if edge == "true" {
		profiles = append(profiles, "edge")
	}
	return strings.Join(profiles, ","), nil
}

// noRuntime is the path of the runtime's executable for an engine adapter without a runtime.
const noRuntime = "/dev/null"

// runtime returns the path of the runtime's executable: noRuntime for an adapter without a runtime; the value of the
// existing .env or of the environment when it names an executable file; otherwise the path the vendor's installer of
// the chosen adapter puts it at, after running that installer.
func (c *config) runtime(ctx context.Context) (string, error) {
	adapter, err := c.adapter(ctx)
	if err != nil {
		return "", err
	}
	if !adapter.Runtime {
		return noRuntime, nil
	}
	current, ok := c.kept(keyRuntime)
	if !ok {
		current, _ = c.o.Env(keyRuntime)
	}
	if executable(current) {
		return current, nil
	}
	err = c.o.Screen.Step(ctx, "Engine runtime", func(ctx context.Context, stdout, stderr io.Writer) error {
		cmd := exec.CommandContext(ctx, "sh", "-c", adapter.Setup.Install) //nolint:gosec // G204: the runtime's install script is the adapter's own.
		cmd.Stdin, cmd.Stdout, cmd.Stderr = c.o.In, stdout, stderr
		cmd.Env = environment(c.o.Environ, "HOME="+c.o.Home)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("sh -c %q: %w", adapter.Setup.Install, err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	path, ok := runtimePath(c.o.Home, adapter)
	if !ok {
		return "", fmt.Errorf("the runtime installer left no executable at %s", path)
	}
	return path, nil
}

// runtimePath returns the path the vendor's installer of adapter puts the runtime's executable at in the home
// directory home, and whether an executable file is there.
func runtimePath(home string, adapter engineadapter.Adapter) (string, bool) {
	path := filepath.Join(home, adapter.Setup.Executable)
	return path, executable(path)
}

// executable reports whether path names a regular file that may be executed.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
