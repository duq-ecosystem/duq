package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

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
