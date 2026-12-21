package install_test

import (
	"maps"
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
			t.Fatal(err)
		}
		s.calls = nil
	}
	return o, s, install.Switch(t.Context(), install.SwitchOptions{
		Dir: o.Dir, Out: o.Out, Err: o.Err, Home: o.Home, Stack: o.Stack, Engines: o.Engines, Channels: o.Channels,
	}, name)
}

func TestASwitchToAnEngineWithARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_ENGINE_URL", providerURL)
	o, s, err := switched(t, existing, withRuntime, true)
	if err != nil {
		t.Fatal(err)
	}
	want := with(existing, "DUQ_ENGINE", withRuntime, "COMPOSE_PROFILES", "runtime", "DUQ_ENGINE_URL", "",
		"DUQ_ENGINE_RUNTIME", s.runtimePath)
	if got := env(t, o.Dir); !maps.Equal(got, want) {
		t.Errorf(".env is %v, want %v", got, want)
	}
	if len(s.calls) != 1 || s.calls[0].args != "up -d --wait" {
		t.Errorf("the switch ran %v, want the start of the stack alone", s.calls)
	}
}

func TestASwitchToAnEngineWithoutARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	existing := with(installation(withRuntime), "DUQ_ENGINE_RUNTIME", "/opt/vendor", "COMPOSE_PROFILES", "runtime")
	o, _, err := switched(t, existing, provider, false)
	if err != nil {
		t.Fatal(err)
	}
	want := with(existing, "DUQ_ENGINE", provider, "COMPOSE_PROFILES", "", "DUQ_ENGINE_URL", providerURL,
		"DUQ_ENGINE_RUNTIME", "/dev/null")
	if got := env(t, o.Dir); !maps.Equal(got, want) {
		t.Errorf(".env is %v, want %v", got, want)
	}
}

func TestASwitchToTheEngineOfTheInstallationChangesNothing(t *testing.T) {
	t.Parallel()
	o, s, err := switched(t, installation(provider), provider, false)
	if err != nil || len(s.calls) != 0 {
		t.Errorf("the switch ended with %v after %v, want nothing run", err, s.calls)
	}
	if got := env(t, o.Dir); !maps.Equal(got, installation(provider)) {
		t.Errorf(".env is %v, want it unchanged", got)
	}
}

func TestAnUnknownEngineIsRefusedWithTheNamesOfTheEngines(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, installation(provider), "gpt", false)
	if want := `unknown engine "gpt": one of provider, vendor`; err == nil || err.Error() != want {
		t.Errorf("the switch fails with %v, want %q", err, want)
	}
}

func TestAMissingRuntimeIsRefusedWithTheInstallCommand(t *testing.T) {
	t.Parallel()
	o, s, err := switched(t, installation(provider), withRuntime, false)
	want := "the runtime of vendor is not installed at " + s.runtimePath + ": run the install command with DUQ_ENGINE=vendor"
	if err == nil || err.Error() != want {
		t.Errorf("the switch fails with %v, want %q", err, want)
	}
	if got := env(t, o.Dir); !maps.Equal(got, installation(provider)) {
		t.Errorf(".env is %v, want it unchanged", got)
	}
}

func TestADirectoryWithoutAnInstallationIsRefused(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t, nil, provider, false)
	if err == nil || !strings.Contains(err.Error(), ".env") {
		t.Errorf("the switch fails with %v, want an error that names .env", err)
	}
}

func TestASwitchOfTheEngineKeepsTheEdge(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_PUBLIC_URL", "https://duq.example", "DUQ_PUBLIC_EDGE", "true",
		"COMPOSE_PROFILES", "edge")
	o, _, err := switched(t, existing, withRuntime, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := env(t, o.Dir)["COMPOSE_PROFILES"]; got != "runtime,edge" {
		t.Errorf("COMPOSE_PROFILES is %q, want runtime,edge", got)
	}
}

func TestAChoiceThatIsNeitherTrueNorFalseStopsTheSwitch(t *testing.T) {
	t.Parallel()
	existing := with(installation(provider), "DUQ_PUBLIC_URL", "https://duq.example", "DUQ_PUBLIC_EDGE", "yes")
	if _, _, err := switched(t, existing, withRuntime, true); err == nil || !strings.Contains(err.Error(), "DUQ_PUBLIC_EDGE") {
		t.Errorf("the switch ends with %v, want an error that names DUQ_PUBLIC_EDGE", err)
	}
}
