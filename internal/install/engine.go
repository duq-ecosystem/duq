package install

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// CoreService is the service of the stack that runs the core.
const CoreService = "duq"

// The service of the stack that runs a vendor's runtime, the profile of the stack that holds it, and the env files.
const (
	runtimeService = "engine"
	runtimeProfile = "runtime"
	voiceProfile   = "voice"
	envFile        = ".env"
	nextEnvFile    = ".env.next"
)

// engineService returns the service of the stack that runs the engine of adapter: the runtime's for an adapter with a
// runtime, the core's for any other.
func engineService(adapter engineadapter.Adapter) string {
	if adapter.Runtime {
		return runtimeService
	}
	return CoreService
}

// start starts the stack of the installation on the engine of adapter from envFile. For an engine without a runtime it
// first removes the runtime's service, which Docker Compose leaves running once its profile is not active.
func start(ctx context.Context, stack Stack, envFile string, adapter engineadapter.Adapter, stdout, stderr io.Writer) error {
	if !adapter.Runtime {
		err := stack.Compose(ctx, envFile, []string{"--profile", runtimeProfile, "rm", "--stop", "--force", runtimeService}, stdout, stderr)
		if err != nil {
			return err
		}
	}
	return stack.Compose(ctx, envFile, []string{"up", "-d", "--wait", "--remove-orphans"}, stdout, stderr)
}

// channelInstall returns the installation of the channel adapter of channels named name; an unknown name and a channel
// that does not implement the pairing are errors.
func channelInstall(channels map[string]channeladapter.Adapter, name string) (*channeladapter.Install, error) {
	adapter, err := channeladapter.Named(channels, name)
	if err != nil {
		return nil, err
	}
	if adapter.Install == nil {
		return nil, fmt.Errorf("%s: %w", name, errNoPairing)
	}
	return adapter.Install, nil
}

// installRuntime runs the vendor's installer of the runtime of the engine adapter, unless it has none or the
// runtime c has is an executable file, and keeps the path of the runtime it installed in c.
func installRuntime(ctx context.Context, o Options, c configuration, adapter engineadapter.Adapter) error {
	if !adapter.Runtime || executable(c.values[keyRuntime]) {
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
	c.values[keyRuntime] = path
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
