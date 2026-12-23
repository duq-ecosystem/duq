package install_test

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// switched switches the installation existing to the engine name, with the runtime of the engine with one installed
// when runtime says so, and returns the options, the stack and the error.
func switched(t *testing.T, existing map[string]string, name string, runtime bool) (install.Options, *stack, error) {
	t.Helper()
	o, s := installer(t, existing, nil, "", &strings.Builder{})
	if runtime {
		if err := s.Run(t.Context(), nil, nil, nil, "sh", "-c", ""); err != nil {
			t.Fatalf("the runtime's installer = %v; want nil", err)
		}
		s.calls = nil
	}
	return o, s, install.Switch(t.Context(), install.SwitchOptions{
		Dir: o.Dir, Out: io.Discard, Err: io.Discard, Home: o.Home, Stack: o.Stack, Engines: o.Engines,
	}, name)
}

// Pipeline: A switch to an engine with a runtime writes its variables.
func TestASwitchToAnEngineWithARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_ENGINE_URL", providerURL)
	o, s, err := switched(t, existing, withRuntime, true)
	if err != nil {
		t.Fatalf("Switch(%q) = %v; want nil", withRuntime, err)
	}
	want := with(existing, "DUQ_ENGINE", withRuntime, "COMPOSE_PROFILES", "runtime", "DUQ_ENGINE_URL", "",
		"DUQ_ENGINE_RUNTIME", s.runtimePath)
	if got := env(t, o.Dir); !maps.Equal(got, want) {
		t.Errorf(".env after Switch is %v; want %v", got, want)
	}
	wantCalls := []call{{kind: "compose", envFile: ".env.next", args: "up -d --wait --remove-orphans"}}
	if !slices.Equal(s.calls, wantCalls) {
		t.Errorf("Switch ran %v; want %v", s.calls, wantCalls)
	}
	if _, err := os.Stat(filepath.Join(o.Dir, ".env.next")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(.env.next) = %v; want not exist", err)
	}
}

// Pipeline: A switch to an engine without a runtime writes its variables.
func TestASwitchToAnEngineWithoutARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, s, err := switched(t, existing, provider, false)
	if err != nil {
		t.Fatalf("Switch(%q) = %v; want nil", provider, err)
	}
	want := with(existing, "DUQ_ENGINE", provider, "COMPOSE_PROFILES", "", "DUQ_ENGINE_URL", providerURL,
		"DUQ_ENGINE_RUNTIME", "/dev/null")
	if got := env(t, o.Dir); !maps.Equal(got, want) {
		t.Errorf(".env after Switch is %v; want %v", got, want)
	}
	wantCalls := []call{
		{kind: "compose", envFile: ".env.next", args: "--profile runtime rm --stop --force engine"},
		{kind: "compose", envFile: ".env.next", args: "up -d --wait --remove-orphans"},
	}
	if !slices.Equal(s.calls, wantCalls) {
		t.Errorf("Switch ran %v; want %v", s.calls, wantCalls)
	}
}

// Pipeline: A switch to the engine of the installation changes nothing.
// Pipeline: A switch to the engine of the installation starts the stack alone.
func TestASwitchToTheEngineOfTheInstallationStartsTheStackAlone(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, s, err := switched(t, existing, withRuntime, false)
	wantCalls := []call{{kind: "compose", envFile: ".env", args: "up -d --wait --remove-orphans"}}
	if err != nil || !slices.Equal(s.calls, wantCalls) {
		t.Errorf("Switch to the engine of the installation = %v after %v; want nil after %v", err, s.calls, wantCalls)
	}
	if got := env(t, o.Dir); !maps.Equal(got, existing) {
		t.Errorf(".env after Switch is %v; want it unchanged", got)
	}
}

func TestASwitchToTheEngineOfTheInstallationReturnsItsStartError(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, s := installer(t, existing, nil, "", io.Discard)
	boom := errors.New("boom")
	s.failed = map[string]error{"compose .env up": boom}
	var out strings.Builder

	err := install.Switch(t.Context(), install.SwitchOptions{
		Dir: o.Dir, Out: &out, Err: io.Discard, Home: o.Home, Stack: o.Stack, Engines: o.Engines,
	}, withRuntime)

	if !errors.Is(err, boom) || out.String() != "" {
		t.Errorf("Switch(%q) = %v and printed %q; want %v and nothing printed", withRuntime, err, out.String(), boom)
	}
}

func TestASwitchFromAnUnknownEngineInEnvIsRefused(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, installation("gone"), provider, false)
	if want := `unknown engine "gone": one of provider, vendor`; err == nil || err.Error() != want {
		t.Errorf("Switch from unknown engine = %v; want %q", err, want)
	}
}

// Pipeline: A switch whose stack did not start goes on when it is run again.
// Pipeline: A switch whose stack fails to start leaves .env unchanged and restarts the old engine.
func TestASwitchWhoseStackFailsToStartLeavesEnvUnchangedAndRestartsTheOldEngine(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, s := installer(t, existing, nil, "", io.Discard)
	boom := errors.New("boom")
	s.failed = map[string]error{"compose .env.next up": boom}
	for range 2 {
		s.calls = nil
		var out strings.Builder
		err := install.Switch(t.Context(), install.SwitchOptions{
			Dir: o.Dir, Out: &out, Err: io.Discard, Home: o.Home, Stack: o.Stack, Engines: o.Engines,
		}, provider)
		wantCalls := []call{
			{kind: "compose", envFile: ".env.next", args: "--profile runtime rm --stop --force engine"},
			{kind: "compose", envFile: ".env.next", args: "up -d --wait --remove-orphans"},
			{kind: "compose", envFile: ".env", args: "up -d --wait --remove-orphans"},
		}
		if !errors.Is(err, boom) || !slices.Equal(s.calls, wantCalls) || out.String() != "" {
			t.Errorf("Switch(%q) = %v after %v and printed %q; want %v after %v and nothing printed",
				provider, err, s.calls, out.String(), boom, wantCalls)
		}
		if got := env(t, o.Dir); !maps.Equal(got, existing) {
			t.Errorf(".env after failed Switch is %v; want %v", got, existing)
		}
		if _, err := os.Stat(filepath.Join(o.Dir, ".env.next")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat(.env.next) after failed Switch = %v; want not exist", err)
		}
	}
}

func TestASwitchFromNoRuntimeToRuntimeRollsBackByRemovingEngineService(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_ENGINE_URL", providerURL)
	o, s := installer(t, existing, nil, "", io.Discard)
	if err := s.Run(t.Context(), nil, nil, nil, "sh", "-c", ""); err != nil {
		t.Fatal(err)
	}
	s.calls = nil
	boom := errors.New("boom")
	s.failed = map[string]error{"compose .env.next up": boom}
	var out strings.Builder

	err := install.Switch(t.Context(), install.SwitchOptions{
		Dir: o.Dir, Out: &out, Err: io.Discard, Home: o.Home, Stack: o.Stack, Engines: o.Engines,
	}, withRuntime)

	wantCalls := []call{
		{kind: "compose", envFile: ".env.next", args: "up -d --wait --remove-orphans"},
		{kind: "compose", envFile: ".env", args: "--profile runtime rm --stop --force engine"},
		{kind: "compose", envFile: ".env", args: "up -d --wait --remove-orphans"},
	}
	if !errors.Is(err, boom) || !slices.Equal(s.calls, wantCalls) || out.String() != "" {
		t.Errorf("Switch(%q) = %v after %v and printed %q; want %v after %v and nothing printed",
			withRuntime, err, s.calls, out.String(), boom, wantCalls)
	}
	if got := env(t, o.Dir); !maps.Equal(got, existing) {
		t.Errorf(".env after failed Switch is %v; want %v", got, existing)
	}
}

// Pipeline: A rollback start error is joined to the first error.
func TestARollbackStartErrorIsJoinedToTheFirstError(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, s := installer(t, existing, nil, "", io.Discard)
	boom, rollback := errors.New("boom"), errors.New("rollback")
	s.failed = map[string]error{
		"compose .env.next up": boom,
		"compose .env up":      rollback,
	}
	var out strings.Builder

	err := install.Switch(t.Context(), install.SwitchOptions{
		Dir: o.Dir, Out: &out, Err: io.Discard, Home: o.Home, Stack: o.Stack, Engines: o.Engines,
	}, provider)

	if !errors.Is(err, boom) || !errors.Is(err, rollback) || out.String() != "" {
		t.Errorf("Switch(%q) = %v and printed %q; want joined %v and %v and nothing printed",
			provider, err, out.String(), boom, rollback)
	}
	if got := env(t, o.Dir); !maps.Equal(got, existing) {
		t.Errorf(".env after failed rollback is %v; want %v", got, existing)
	}
	if _, err := os.Stat(filepath.Join(o.Dir, ".env.next")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(.env.next) after failed rollback = %v; want not exist", err)
	}
}

// Pipeline: An unknown engine is refused with the names of the engines.
func TestAnUnknownEngineIsRefusedWithTheNamesOfTheEngines(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, installation(provider), "gpt", false)
	if want := `unknown engine "gpt": one of provider, vendor`; err == nil || err.Error() != want {
		t.Errorf("Switch = %v; want %q", err, want)
	}
}

// Pipeline: A missing runtime is refused with the install command.
func TestAMissingRuntimeIsRefusedWithTheInstallCommand(t *testing.T) {
	t.Parallel()
	o, s, err := switched(t, installation(provider), withRuntime, false)
	want := "the runtime of vendor is not installed at " + s.runtimePath + ": run the install command with DUQ_ENGINE=vendor"
	if err == nil || err.Error() != want {
		t.Errorf("Switch = %v; want %q", err, want)
	}
	if got := env(t, o.Dir); !maps.Equal(got, installation(provider)) {
		t.Errorf(".env after Switch is %v; want it unchanged", got)
	}
}

// Pipeline: A directory without an installation is refused.
func TestADirectoryWithoutAnInstallationIsRefused(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, nil, provider, false)
	if err == nil || !strings.Contains(err.Error(), ".env") {
		t.Errorf("Switch without an installation = %v; want an error that names .env", err)
	}
}
