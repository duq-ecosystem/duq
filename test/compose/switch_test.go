package compose

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
	installcompose "github.com/duq-ecosystem/duq/internal/install/compose"
)

// Pipeline: Starting from .env.next and renaming over .env keeps container IDs unchanged.
func TestStartingFromEnvNextAndRenamingOverEnvKeepsContainerIDsUnchanged(t *testing.T) {
	t.Parallel()
	image := builtImage(t)
	dir := t.TempDir()
	project := uniqueProject(t)
	env := exampleEnvWith(map[string]string{
		"COMPOSE_PROJECT_NAME": project,
		"DUQ_IMAGE":            image,
		"DUQ_HTTP_PORT":        freePort(t),
		"DUQ_NODES_PORT":       freePort(t),
		"DUQ_ENGINE":           "native",
		"DUQ_ENGINE_RUNTIME":   "/dev/null",
		"COMPOSE_PROFILES":     "",
	})
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(deploy.Compose), 0o600); err != nil {
		t.Fatal(err)
	}
	nextPath := filepath.Join(dir, ".env.next")
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(nextPath, []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	stack := installcompose.Stack{
		Host: installcompose.Host{Dir: dir, Environ: os.Environ(), Out: io.Discard, Err: io.Discard},
	}
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-directory", dir, "down", "--volumes"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	var out bytes.Buffer
	if err := stack.Compose(t.Context(), ".env.next", []string{"up", "-d", "--wait", "packages"}, &out, &out); err != nil {
		t.Fatalf("Compose(.env.next, up) = %v\n%s", err, out.String())
	}
	id1, err := run(t, "docker", "compose", "--project-directory", dir, "--env-file", nextPath, "ps", "-q", "packages")
	if err != nil {
		t.Fatalf("ps -q packages before rename: %v\n%s", err, id1)
	}
	id1 = strings.TrimSpace(id1)
	if id1 == "" {
		t.Fatal("ps -q packages before rename returned empty container ID")
	}

	if err := os.Rename(nextPath, envPath); err != nil {
		t.Fatalf("Rename(.env.next, .env) = %v", err)
	}
	out.Reset()
	if err := stack.Compose(t.Context(), ".env", []string{"up", "-d", "--wait", "packages"}, &out, &out); err != nil {
		t.Fatalf("Compose(.env, up) = %v\n%s", err, out.String())
	}
	id2, err := run(t, "docker", "compose", "--project-directory", dir, "--env-file", envPath, "ps", "-q", "packages")
	if err != nil {
		t.Fatalf("ps -q packages after rename: %v\n%s", err, id2)
	}
	id2 = strings.TrimSpace(id2)
	if id2 != id1 {
		t.Errorf("container ID after renaming .env.next over .env = %q; want %q (unchanged)", id2, id1)
	}
}
