package install

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

// installation returns the variables of an installation on the engine named engine, with the provider's address and
// the runtime's path, whose other variables differ from .env.example.
func installation(engine, url, runtime string) map[string]string {
	values := parseEnv(deploy.EnvExample)
	values["DUQ_POSTGRES_PASSWORD"] = "password"
	values["DUQ_STORE_KEY"] = strings.Repeat("0123456789abcdef", 4)
	values["DUQ_NODE_KEY"] = strings.Repeat("fedcba9876543210", 4)
	values["DUQ_HTTP_PORT"] = "8081"
	values["DUQ_ENGINE"] = engine
	values["DUQ_ENGINE_URL"] = url
	values["DUQ_ENGINE_RUNTIME"] = runtime
	values["COMPOSE_PROFILES"] = ""
	if url == "" {
		values["COMPOSE_PROFILES"] = "runtime"
	}
	return values
}

// installedAt returns an install directory whose .env holds values, in the lines of .env.example.
func installedAt(t *testing.T, values map[string]string) string {
	t.Helper()
	var text strings.Builder
	for line := range strings.Lines(deploy.EnvExample) {
		key, _, isVariable := strings.Cut(line, "=")
		if !isVariable || strings.HasPrefix(line, "#") {
			text.WriteString(line)
			continue
		}
		text.WriteString(key + "=" + values[key] + "\n")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// withExecutable returns a home directory with an executable file at the relative path.
func withExecutable(t *testing.T, path string) string {
	t.Helper()
	home := t.TempDir()
	path = filepath.Join(home, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o700); err != nil { //nolint:gosec // G306: the runtime is executable.
		t.Fatal(err)
	}
	return home
}

func TestASwitchToAnEngineWithARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	existing := installation("native", "https://api.deepseek.com", noRuntime)
	home := withExecutable(t, ".local/bin/claude")
	text, changed, err := switched(t.Context(), installedAt(t, existing), "claude", home)
	if err != nil || !changed {
		t.Fatalf("the switch reports %v, %v; want a change", changed, err)
	}
	want := maps.Clone(existing)
	want["DUQ_ENGINE"] = "claude"
	want["COMPOSE_PROFILES"] = "runtime"
	want["DUQ_ENGINE_URL"] = ""
	want["DUQ_ENGINE_RUNTIME"] = filepath.Join(home, ".local/bin/claude")
	if got := parseEnv(text); !maps.Equal(got, want) {
		t.Errorf(".env is %v, want %v", got, want)
	}
}

func TestASwitchToAnEngineWithoutARuntimeWritesItsVariables(t *testing.T) {
	t.Parallel()
	home := withExecutable(t, ".local/bin/claude")
	existing := installation("claude", "", filepath.Join(home, ".local/bin/claude"))
	text, changed, err := switched(t.Context(), installedAt(t, existing), "native", home)
	if err != nil || !changed {
		t.Fatalf("the switch reports %v, %v; want a change", changed, err)
	}
	want := maps.Clone(existing)
	want["DUQ_ENGINE"] = "native"
	want["COMPOSE_PROFILES"] = ""
	want["DUQ_ENGINE_URL"] = "https://api.deepseek.com"
	want["DUQ_ENGINE_RUNTIME"] = "/dev/null"
	if got := parseEnv(text); !maps.Equal(got, want) {
		t.Errorf(".env is %v, want %v", got, want)
	}
}

func TestASwitchToTheEngineOfTheInstallationChangesNothing(t *testing.T) {
	t.Parallel()
	home := withExecutable(t, ".local/bin/claude")
	dir := installedAt(t, installation("claude", "", filepath.Join(home, ".local/bin/claude")))
	if _, changed, err := switched(t.Context(), dir, "claude", home); err != nil || changed {
		t.Errorf("the switch reports %v, %v; want no change", changed, err)
	}
}

func TestAnUnknownEngineIsRefusedWithTheNamesOfTheEngines(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t.Context(), t.TempDir(), "gpt", t.TempDir())
	want := `unknown engine "gpt": one of antigravity, claude, native`
	if err == nil || err.Error() != want {
		t.Errorf("the switch fails with %v, want %q", err, want)
	}
}

func TestAMissingRuntimeIsRefusedWithTheInstallCommand(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := installedAt(t, installation("native", "https://api.deepseek.com", noRuntime))
	_, _, err := switched(t.Context(), dir, "claude", home)
	want := "the runtime of claude is not installed at " + filepath.Join(home, ".local/bin/claude") +
		": run the install command with DUQ_ENGINE=claude"
	if err == nil || err.Error() != want {
		t.Errorf("the switch fails with %v, want %q", err, want)
	}
}

func TestADirectoryWithoutAnInstallationIsRefused(t *testing.T) {
	t.Parallel()
	_, _, err := switched(t.Context(), t.TempDir(), "native", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), ".env") {
		t.Errorf("the switch fails with %v, want an error that names .env", err)
	}
}

func TestASwitchOfTheEngineKeepsTheEdge(t *testing.T) {
	t.Parallel()
	existing := installation("native", "https://api.deepseek.com", noRuntime)
	existing["DUQ_PUBLIC_URL"] = "https://duq.example"
	existing["DUQ_PUBLIC_EDGE"] = "true"
	existing["COMPOSE_PROFILES"] = "edge"
	text, _, err := switched(t.Context(), installedAt(t, existing), "antigravity", withExecutable(t, ".local/bin/agy"))
	if err != nil {
		t.Fatal(err)
	}
	if got := parseEnv(text)["COMPOSE_PROFILES"]; got != "runtime,edge" {
		t.Errorf("COMPOSE_PROFILES is %q, want runtime,edge", got)
	}
}

func TestAChoiceThatIsNeitherTrueNorFalseStopsTheSwitch(t *testing.T) {
	t.Parallel()
	existing := installation("native", "https://api.deepseek.com", noRuntime)
	existing["DUQ_PUBLIC_URL"] = "https://duq.example"
	existing["DUQ_PUBLIC_EDGE"] = "yes"
	_, _, err := switched(t.Context(), installedAt(t, existing), "antigravity", withExecutable(t, ".local/bin/agy"))
	if err == nil || !strings.Contains(err.Error(), "DUQ_PUBLIC_EDGE") {
		t.Errorf("the switch ends with %v, want an error that names DUQ_PUBLIC_EDGE", err)
	}
}
