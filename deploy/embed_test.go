package deploy

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// exampleValue returns the value of the variable key in .env.example, and whether it is there.
func exampleValue(key string) (string, bool) {
	for line := range strings.Lines(EnvExample) {
		if value, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), key+"="); ok {
			return value, true
		}
	}
	return "", false
}

func TestInstallScriptAndExampleConfigurationNameOneImage(t *testing.T) {
	t.Parallel()
	script, err := os.ReadFile(filepath.Join("..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^\s*DUQ_IMAGE=\$\{DUQ_IMAGE:-([^}]+)\}$`).FindSubmatch(script)
	if match == nil {
		t.Fatal("scripts/install.sh has no line DUQ_IMAGE=${DUQ_IMAGE:-<image>}")
	}
	example, ok := exampleValue("DUQ_IMAGE")
	if !ok {
		t.Fatal("deploy/.env.example has no DUQ_IMAGE")
	}
	if got := string(match[1]); got != example {
		t.Errorf("scripts/install.sh names the image %s, deploy/.env.example %s", got, example)
	}
}

func TestTheExampleConfigurationHasTheStoreKeyAndNoToken(t *testing.T) {
	t.Parallel()
	if _, ok := exampleValue("DUQ_STORE_KEY"); !ok {
		t.Error("deploy/.env.example has no DUQ_STORE_KEY")
	}
	if _, ok := exampleValue("DUQ_TELEGRAM_BOT_TOKEN"); ok {
		t.Error("deploy/.env.example has DUQ_TELEGRAM_BOT_TOKEN")
	}
}

func TestTheCoreIsGivenTheStoreKeyAndNoToken(t *testing.T) {
	t.Parallel()
	if !strings.Contains(Compose, "\n      DUQ_STORE_KEY: ${DUQ_STORE_KEY:?}\n") {
		t.Error("compose.yaml does not give the service duq DUQ_STORE_KEY")
	}
	if strings.Contains(Compose, "DUQ_TELEGRAM_BOT_TOKEN") {
		t.Error("compose.yaml names DUQ_TELEGRAM_BOT_TOKEN")
	}
}

func TestTheExampleConfigurationHasTheComposeProfiles(t *testing.T) {
	t.Parallel()
	if value, ok := exampleValue("COMPOSE_PROFILES"); !ok || value != "" {
		t.Errorf("deploy/.env.example has COMPOSE_PROFILES=%q, %v; want it empty", value, ok)
	}
}
