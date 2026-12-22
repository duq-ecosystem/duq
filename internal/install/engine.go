package install

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// CoreService is the service of the stack that runs the core.
const CoreService = "duq"

// The service of the stack that runs a vendor's runtime, and the profile of the stack that holds it.
const (
	runtimeService = "engine"
	runtimeProfile = "runtime"
)

// engineService returns the service of the stack that runs the engine of adapter: the runtime's for an adapter with a
// runtime, the core's for any other.
func engineService(adapter engineadapter.Adapter) string {
	if adapter.Runtime {
		return runtimeService
	}
	return CoreService
}

// start starts the stack of the installation on the engine of adapter. For an engine without a runtime it first
// removes the runtime's service, which Docker Compose leaves running once its profile is not active.
func start(ctx context.Context, stack Stack, adapter engineadapter.Adapter, stdout, stderr io.Writer) error {
	if !adapter.Runtime {
		err := stack.Compose(ctx, []string{"--profile", runtimeProfile, "rm", "--stop", "--force", runtimeService}, stdout, stderr)
		if err != nil {
			return err
		}
	}
	return stack.Compose(ctx, []string{"up", "-d", "--wait", "--remove-orphans"}, stdout, stderr)
}

// engineAdapter returns the engine adapter of engines named name; an unknown name is an error that names the engines.
func engineAdapter(engines map[string]engineadapter.Adapter, name string) (engineadapter.Adapter, error) {
	adapter, ok := engines[name]
	if !ok {
		return engineadapter.Adapter{}, fmt.Errorf("unknown engine %q: one of %s", name,
			strings.Join(slices.Sorted(maps.Keys(engines)), ", "))
	}
	return adapter, nil
}

// channelInstall returns the installation of the channel adapter of channels named name; an unknown name and a channel
// that does not implement the pairing are errors.
func channelInstall(channels map[string]channeladapter.Adapter, name string) (*channeladapter.Install, error) {
	adapter, ok := channels[name]
	if !ok {
		return nil, fmt.Errorf("unknown channel %q: one of %s", name, strings.Join(slices.Sorted(maps.Keys(channels)), ", "))
	}
	if adapter.Install == nil {
		return nil, fmt.Errorf("%s: %w", name, errNoPairing)
	}
	return adapter.Install, nil
}

// installRuntime runs the vendor's installer of the runtime of the engine adapter, unless it has none or the current
// runtime of c is an executable file, and keeps the path of the runtime it installed in c.
func installRuntime(ctx context.Context, o Options, c configuration, adapter engineadapter.Adapter) error {
	if current, _ := c.current(keyRuntime); !adapter.Runtime || executable(current) {
		return nil
	}
	err := o.Screen.Step(ctx, "Engine runtime", func(ctx context.Context, stdout, stderr io.Writer) error {
		return o.Machine.Run(ctx, []string{"HOME=" + o.Home}, stdout, stderr, "sh", "-c", adapter.Setup.Install)
	})
	if err != nil {
		return err
	}
	path, ok := runtimePath(o.Home, adapter)
	if !ok {
		return fmt.Errorf("the runtime installer left no executable at %s", path)
	}
	c.found[keyRuntime] = path
	return nil
}

// runtimePath returns the path of the runtime of adapter in the home directory home, and whether it is installed there.
func runtimePath(home string, adapter engineadapter.Adapter) (string, bool) {
	path := filepath.Join(home, adapter.Setup.Executable)
	return path, executable(path)
}

// executable reports whether path names a regular file that may be executed.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
