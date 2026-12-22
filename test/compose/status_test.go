package compose

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	installcompose "github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// Pipeline: The exit status of Docker's own failure is not a no.
// The status command is a shell in the stack's own Postgres image that ends with the exit status it is named by, run
// by Docker Compose as the installer runs a status.
func TestTheExitStatusOfDockersOwnFailureIsNotANo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	services := `services:
  status:
    image: ` + stackImage(t, "postgres") + `
    entrypoint: ["sh", "-c", "exit \"$$0\""]
`
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(services), 0o600); err != nil {
		t.Fatal(err)
	}
	stack := installcompose.Stack{Host: installcompose.Host{Dir: dir, Environ: os.Environ(), Out: io.Discard, Err: io.Discard}}
	status := func(code int) (bool, error) {
		return stack.Status(t.Context(), "status", strconv.Itoa(code), programs.StatusFlag, io.Discard, io.Discard)
	}
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-directory", dir, "down"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	if yes, err := status(0); !yes || err != nil {
		t.Errorf("the status of the exit status 0 = %v, %v; want yes", yes, err)
	}
	if yes, err := status(3); yes || err != nil {
		t.Errorf("the status of the exit status 3 = %v, %v; want no", yes, err)
	}
	for _, code := range []int{1, 2, 125} {
		_, err := status(code)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != code {
			t.Errorf("the status of the exit status %d = %v; want an error that holds the exit status %d", code, err, code)
		}
	}
}

// stackImage returns the image of the service of compose.yaml, as Docker Compose reads it with the example
// configuration.
func stackImage(t *testing.T, service string) string {
	t.Helper()
	out, err := run(t, "docker", "compose", "--env-file", ".env.example", "config", "--format", "json")
	if err != nil {
		t.Fatalf("docker compose config: %v\n%s", err, out)
	}
	var config struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &config); err != nil {
		t.Fatal(err)
	}
	if config.Services[service].Image == "" {
		t.Fatalf("compose.yaml has no image of %s", service)
	}
	return config.Services[service].Image
}
