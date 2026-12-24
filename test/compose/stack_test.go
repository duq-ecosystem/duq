package compose

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
	engineregistry "github.com/duq-ecosystem/duq/internal/engine/registry"
)

// service is what docker compose ps --format json tells of a container of the stack.
type service struct {
	Service    string `json:"Service"`
	Health     string `json:"Health"`
	Publishers []struct {
		PublishedPort int `json:"PublishedPort"`
	} `json:"Publishers"`
}

// Pipeline: The services beside the core become healthy on the real Docker Compose.
// Pipeline: The image runs both kinds of package.
// Pipeline: Stack configuration exposes no Postgres or public ports on voice service
// The runtime is the test's own executable file: the service engine mounts it, and nothing runs it.
func TestTheServicesBesideTheCoreBecomeHealthy(t *testing.T) {
	t.Parallel()
	image := builtImage(t)
	dir := t.TempDir()
	runtime, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	project := uniqueProject(t)
	env := exampleEnvWith(map[string]string{"COMPOSE_PROJECT_NAME": project, "DUQ_IMAGE": image,
		"DUQ_HTTP_PORT": freePort(t), "DUQ_NODES_PORT": freePort(t),
		"DUQ_ENGINE": withRuntime(t), "DUQ_ENGINE_RUNTIME": runtime, "COMPOSE_PROFILES": "runtime"})
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(deploy.Compose), 0o600); err != nil {
		t.Fatal(err)
	}
	stack := []string{"compose", "--project-directory", dir}
	t.Cleanup(func() {
		if out, err := run(t, "docker", append(stack, "down", "--volumes")...); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	if out, err := run(t, "docker", append(stack, "up", "-d", "--wait", "postgres", "engine", "packages", "voice")...); err != nil {
		t.Fatalf("docker compose up: %v\n%s", err, out)
	}

	out, err := run(t, "docker", append(stack, "ps", "--format", "json")...)
	if err != nil {
		t.Fatalf("docker compose ps: %v\n%s", err, out)
	}
	healthy := map[string]bool{}
	for line := range strings.Lines(out) {
		var s service
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("docker compose ps printed %q: %v", line, err)
		}
		healthy[s.Service] = s.Health == "healthy"
		for _, p := range s.Publishers {
			if p.PublishedPort != 0 {
				t.Errorf("the service %s publishes the port %d; want none", s.Service, p.PublishedPort)
			}
		}
	}
	if want := map[string]bool{"postgres": true, "engine": true, "packages": true, "voice": true}; !maps.Equal(healthy, want) {
		t.Errorf("docker compose ps shows the services healthy %v; want %v", healthy, want)
	}

	for _, runner := range []string{"npx", "uvx"} {
		if out, err := run(t, "docker", append(stack, "exec", "packages", runner, "--version")...); err != nil {
			t.Errorf("%s in the service packages: %v\n%s", runner, err, out)
		}
	}

	if out, err := run(t, "docker", append(stack, "down", "--volumes")...); err != nil {
		t.Fatalf("docker compose down: %v\n%s", err, out)
	}
	label := "label=com.docker.compose.project=" + project
	for _, list := range [][]string{{"container", "ls", "--all"}, {"volume", "ls"}} {
		if out, err := run(t, "docker", append(list, "--quiet", "--filter", label)...); err != nil || out != "" {
			t.Errorf("docker %s of the project after down = %q, %v; want nothing", list, out, err)
		}
	}
}

// withRuntime returns the first name, in sorted order, of an engine adapter with a runtime.
func withRuntime(t *testing.T) string {
	t.Helper()
	adapters := engineregistry.Adapters()
	for _, name := range slices.Sorted(maps.Keys(adapters)) {
		if adapters[name].Runtime {
			return name
		}
	}
	t.Fatal("no engine adapter has a runtime")
	return ""
}
