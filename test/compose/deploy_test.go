package compose

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeploymentRefusesACommitThatIsNotOnMaster(t *testing.T) { //nolint:paralleltest // the tests of test/compose share the machine's one Docker.
	dir := t.TempDir()
	program := installer(t, builtImage(t), dir)
	var env []byte
	var repository string
	for _, line := range exampleEnv() {
		if value, ok := strings.CutPrefix(line, "DUQ_IMAGE="); ok {
			env = []byte(line + "\n")
			repository = value[:strings.LastIndex(value, ":")]
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), env, 0o600); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(program) //nolint:gosec // G304: the installer the test took out of the image.
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("0", 40)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), program, "deploy", hash) //nolint:gosec // G204: the installer the test took out of the image.
	cmd.Stderr = &stderr
	err = cmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("duq deploy ended with %v, want the exit status 1", err)
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if want := "duq: docker pull --quiet " + repository + ":" + hash + ": exit status 1"; lines[len(lines)-1] != want {
		t.Errorf("the last line of stderr is %q, want %q", lines[len(lines)-1], want)
	}
	if after, err := os.ReadFile(filepath.Join(dir, ".env")); err != nil || !bytes.Equal(after, env) { //nolint:gosec // G304: a path in the test's temporary directory.
		t.Errorf(".env changed (%v): %q", err, after)
	}
	if after, err := os.ReadFile(program); err != nil || !bytes.Equal(after, installed) { //nolint:gosec // G304: the installer the test took out of the image.
		t.Errorf("duq changed (%v)", err)
	}
}
