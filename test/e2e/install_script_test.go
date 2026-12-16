package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestInstallScriptAndExampleConfigurationNameOneImage(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^\s*DUQ_IMAGE=\$\{DUQ_IMAGE:-([^}]+)\}$`).FindSubmatch(script)
	if match == nil {
		t.Fatal("scripts/install.sh has no line DUQ_IMAGE=${DUQ_IMAGE:-<image>}")
	}
	if got, want := string(match[1]), envValue(t, exampleLines(), "DUQ_IMAGE"); got != want {
		t.Errorf("scripts/install.sh names the image %s, deploy/.env.example %s", got, want)
	}
}
