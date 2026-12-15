package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// runScript runs install.sh with a PATH that holds only an id program that prints uid, so there is no docker.
func runScript(t *testing.T, uid string) (stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte("#!/bin/sh\necho "+uid+"\n"), 0o700); err != nil { //nolint:gosec // G306: a program.
		t.Fatal(err)
	}
	_, stderr, code = run(t, "/bin/sh", []string{"PATH=" + dir}, filepath.Join(repoRoot, "install.sh"))
	return stderr, code
}

func TestInstallScriptRefusesAUserOtherThanRoot(t *testing.T) {
	stderr, code := runScript(t, "1000")
	if code == 0 || stderr != "install: run as root\n" {
		t.Errorf("exit code %d and stderr %q, want a non-zero code and %q", code, stderr, "install: run as root\n")
	}
}

func TestInstallScriptRefusesAMachineWithoutDocker(t *testing.T) {
	stderr, code := runScript(t, "0")
	const want = "install: Docker with the Compose plugin is required\n"
	if code == 0 || stderr != want {
		t.Errorf("exit code %d and stderr %q, want a non-zero code and %q", code, stderr, want)
	}
}

func TestInstallScriptAndExampleConfigurationNameOneImage(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(repoRoot, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^\s*DUQ_IMAGE=\$\{DUQ_IMAGE:-([^}]+)\}$`).FindSubmatch(script)
	if match == nil {
		t.Fatal("install.sh has no line DUQ_IMAGE=${DUQ_IMAGE:-<image>}")
	}
	if got, want := string(match[1]), envValue(t, exampleLines(), "DUQ_IMAGE"); got != want {
		t.Errorf("install.sh names the image %s, .env.example %s", got, want)
	}
}
