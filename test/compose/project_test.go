package compose

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// projectFiles returns the configuration files docker compose ls names for the project name.
func projectFiles(t *testing.T, name string) string {
	t.Helper()
	out, err := run(t, "docker", "compose", "ls", "--all", "--filter", "name="+name, "--format", "json")
	if err != nil {
		t.Fatalf("docker compose ls: %v\n%s", err, out)
	}
	var projects []struct {
		Name        string `json:"Name"`
		ConfigFiles string `json:"ConfigFiles"`
	}
	if err := json.Unmarshal([]byte(out), &projects); err != nil {
		t.Fatalf("docker compose ls printed %q: %v", out, err)
	}
	for _, p := range projects {
		if p.Name == name {
			return p.ConfigFiles
		}
	}
	t.Fatalf("docker compose ls names no project %s:\n%s", name, out)
	return ""
}

func TestTheRealComposeKeepsTheContainersOfTheProjectThatWasNotEntered(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	image := builtImage(t)
	project := uniqueProject(t)
	other := t.TempDir()
	definition := "services:\n  postgres:\n    image: " + image + "\n    command: [\"--help\"]\n"
	if err := os.WriteFile(filepath.Join(other, "compose.yaml"), []byte(definition), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if out, err := run(t, "docker", "compose", "--project-directory", other, "--project-name", project, "down"); err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})
	if out, err := run(t, "docker", "compose", "--project-directory", other, "--project-name", project, "up", "-d"); err != nil {
		t.Fatalf("docker compose up: %v\n%s", err, out)
	}
	containers := func() string {
		out, err := run(t, "docker", "compose", "--project-directory", other, "--project-name", project, "ps", "--all", "--quiet", "postgres")
		if err != nil {
			t.Fatalf("docker compose ps: %v\n%s", err, out)
		}
		return out
	}
	before, files := containers(), projectFiles(t, project)

	cmd := exec.CommandContext(t.Context(), installer(t, image, t.TempDir()), "install", "--dir", t.TempDir()) //nolint:gosec // G204: the installer the test took out of the image.
	cmd.Env = append(os.Environ(), "DUQ_IMAGE="+image, "COMPOSE_PROJECT_NAME="+project)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err == nil || !strings.Contains(output.String(), "the Compose project "+project+" already exists") {
		t.Errorf("Run() of the installer under the project %s = %v; want an error that names it\n%s", project, err, output.String())
	}

	if after := containers(); after != before {
		t.Errorf("the container of postgres of %s is %q after the installer; want %q", project, after, before)
	}
	if after := projectFiles(t, project); after != files {
		t.Errorf("docker compose ls names %q for %s after the installer; want %q", after, project, files)
	}
}
