package install

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
)

// engine lists the engine adapters by number and asks for a number until the answer names one.
func (c *config) engine(context.Context) (string, error) {
	names := registry.Names()
	for n, name := range names {
		if _, err := fmt.Fprintf(c.o.Out, "%d) %s\n", n+1, name); err != nil {
			return "", err
		}
	}
	question := fmt.Sprintf("Engine [1-%d]: ", len(names))
	for {
		answer, err := c.ask(question)
		if err != nil {
			return "", err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(names) {
			return names[n-1], nil
		}
	}
}

// model returns the model the chosen engine adapter names.
func (c *config) model(ctx context.Context) (string, error) {
	adapter, err := c.adapter(ctx)
	if err != nil {
		return "", err
	}
	return adapter.Setup.Model, nil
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
func (c *config) adapter(ctx context.Context) (engine.Adapter, error) {
	name, err := c.value(ctx, keyEngine)
	if err != nil {
		return engine.Adapter{}, err
	}
	adapter, err := registry.Get(name)
	if err != nil {
		return engine.Adapter{}, fmt.Errorf("%s: %w", keyEngine, err)
	}
	return adapter, nil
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
	if adapter.Setup.Install == "" {
		return noRuntime, nil
	}
	current, ok := c.kept(keyRuntime)
	if !ok {
		current, _ = c.o.Env(keyRuntime)
	}
	if executable(current) {
		return current, nil
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", adapter.Setup.Install)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.o.In, c.o.Out, c.o.Err
	cmd.Env = append(os.Environ(), "HOME="+c.o.Home)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("sh -c %q: %w", adapter.Setup.Install, err)
	}
	path := filepath.Join(c.o.Home, adapter.Setup.Executable)
	if !executable(path) {
		return "", fmt.Errorf("the runtime installer left no executable at %s", path)
	}
	return path, nil
}

// executable reports whether path names a regular file that may be executed.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
