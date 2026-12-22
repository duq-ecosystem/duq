package install_test

import (
	"errors"
	"io"
	"maps"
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
	if len(s.calls) != 1 || s.calls[0].args != "up -d --wait --remove-orphans" {
		t.Errorf("Switch ran %v; want the start of the stack alone", s.calls)
	}
}

func TestASwitchToAnEngineWithoutARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, _, err := switched(t, existing, provider, false)
	if err != nil {
		t.Fatalf("Switch(%q) = %v; want nil", provider, err)
	}
	want := with(existing, "DUQ_ENGINE", provider, "COMPOSE_PROFILES", "", "DUQ_ENGINE_URL", providerURL,
		"DUQ_ENGINE_RUNTIME", "/dev/null")
	if got := env(t, o.Dir); !maps.Equal(got, want) {
		t.Errorf(".env after Switch is %v; want %v", got, want)
	}
}

func TestASwitchToTheEngineOfTheInstallationStartsTheStackAlone(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, s, err := switched(t, existing, withRuntime, false)
	if err != nil || len(s.calls) != 1 || s.calls[0].args != "up -d --wait --remove-orphans" {
		t.Errorf("Switch to the engine of the installation = %v after %v; want nil after the start of the stack alone", err, s.calls)
	}
	if got := env(t, o.Dir); !maps.Equal(got, existing) {
		t.Errorf(".env after Switch is %v; want it unchanged", got)
	}
}

func TestASwitchWhoseStackDidNotStartGoesOnWhenItIsRunAgain(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(withRuntime), nil, "", io.Discard)
	boom := errors.New("boom")
	s.failed = map[string]error{"compose up": boom}
	for range 2 {
		s.calls = nil
		var out strings.Builder
		err := install.Switch(t.Context(), install.SwitchOptions{
			Dir: o.Dir, Out: &out, Err: io.Discard, Home: o.Home, Stack: o.Stack, Engines: o.Engines,
		}, provider)
		started := slices.ContainsFunc(s.calls, func(c call) bool { return c.args == "up -d --wait --remove-orphans" })
		if !errors.Is(err, boom) || !started || out.String() != "" {
			t.Errorf("Switch(%q) = %v after %v and printed %q; want %v after the start of the stack, and nothing printed",
				provider, err, s.calls, out.String(), boom)
		}
	}
}

func TestAnUnknownEngineIsRefusedWithTheNamesOfTheEngines(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, installation(provider), "gpt", false)
	if want := `unknown engine "gpt": one of provider, vendor`; err == nil || err.Error() != want {
		t.Errorf("Switch = %v; want %q", err, want)
	}
}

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

func TestADirectoryWithoutAnInstallationIsRefused(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, nil, provider, false)
	if err == nil || !strings.Contains(err.Error(), ".env") {
		t.Errorf("Switch without an installation = %v; want an error that names .env", err)
	}
}
