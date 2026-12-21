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

// placement is where an engine runs: the service of the stack, the profile of the stack it needs, and whether its
// runtime is installed on the machine.
type placement struct {
	service, profile string
	runtime          bool
}

// placed returns where the engine of adapter runs: an adapter with a runtime in the service of the runtime, under its
// profile, with the runtime installed; any other in the core's service.
func placed(adapter engineadapter.Adapter) placement {
	if adapter.Runtime {
		return placement{service: runtimeService, profile: runtimeProfile, runtime: true}
	}
	return placement{service: CoreService}
}

// profiles returns the Compose profiles of the stack, joined by a comma: the engine's, and edge when Duq serves its
// public address itself.
func (p placement) profiles(edge bool) string {
	profiles := []string{p.profile}
	if edge {
		profiles = append(profiles, "edge")
	}
	return strings.Join(slices.DeleteFunc(profiles, func(s string) bool { return s == "" }), ",")
}

// start starts the stack of the installation on the engine of p. For an engine without a runtime it first removes the
// runtime's service, which Docker Compose leaves running once its profile is not active.
func start(ctx context.Context, stack Stack, p placement, stdout, stderr io.Writer) error {
	if !p.runtime {
		err := stack.Compose(ctx, []string{"--profile", runtimeProfile, "rm", "--stop", "--force", runtimeService}, stdout, stderr)
		if err != nil {
			return err
		}
	}
	return stack.Compose(ctx, []string{"up", "-d", "--wait"}, stdout, stderr)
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

// installRuntime runs the vendor's installer of the runtime of the engine of c, unless it has none or the current
// runtime is an executable file, and keeps the path of the runtime it installed in c.
func installRuntime(ctx context.Context, o Options, c configuration) error {
	adapter, err := engineAdapter(o.Engines, c.value(keyEngine))
	if err != nil {
		return fmt.Errorf("%s: %w", keyEngine, err)
	}
	if current, _ := c.current(keyRuntime); !placed(adapter).runtime || executable(current) {
		return nil
	}
	err = o.Screen.Step(ctx, "Engine runtime", func(ctx context.Context, stdout, stderr io.Writer) error {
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
