package install

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

func TestTheStoreKeyIsGenerated(t *testing.T) {
	t.Parallel()
	key, err := newConfig(&menu{}, map[string]string{}).value(t.Context(), "DUQ_STORE_KEY")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(key) {
		t.Errorf("DUQ_STORE_KEY is %q, want 64 hexadecimal digits", key)
	}
}

func TestAnExistingStoreKeyIsKept(t *testing.T) {
	t.Parallel()
	existing := map[string]string{"DUQ_STORE_KEY": strings.Repeat("0123456789abcdef", 4)}
	key, err := newConfig(&menu{}, existing).value(t.Context(), "DUQ_STORE_KEY")
	if err != nil || key != existing["DUQ_STORE_KEY"] {
		t.Errorf("DUQ_STORE_KEY is %q, %v; want the existing %q", key, err, existing["DUQ_STORE_KEY"])
	}
}

func TestTheWrittenConfigurationHoldsNoCredential(t *testing.T) {
	t.Parallel()
	existing := parseEnv(deploy.EnvExample)
	_, _, existing["DUQ_ENGINE"] = engines(t)
	token := "1:" + strings.Repeat("a", 35)
	o := Options{Screen: &menu{}, Env: func(key string) (string, bool) { return token, key == "DUQ_TELEGRAM_BOT_TOKEN" }}
	text, err := configure(t.Context(), o, existing)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "DUQ_TELEGRAM_BOT_TOKEN") || strings.Contains(text, token) {
		t.Errorf(".env holds the credential:\n%s", text)
	}
}

func TestTheNodesKeyIsGeneratedOnce(t *testing.T) {
	t.Parallel()
	_, _, without := engines(t)
	o := Options{Screen: &menu{}, Env: func(key string) (string, bool) { return without, key == "DUQ_ENGINE" }}
	existing := parseEnv(deploy.EnvExample)
	delete(existing, "DUQ_NODE_KEY")
	first, err := configure(t.Context(), o, existing)
	if err != nil {
		t.Fatal(err)
	}
	key := parseEnv(first)["DUQ_NODE_KEY"]
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(key) {
		t.Fatalf("DUQ_NODE_KEY is %q, want 64 hexadecimal digits", key)
	}
	second, err := configure(t.Context(), o, parseEnv(first))
	if err != nil {
		t.Fatal(err)
	}
	if again := parseEnv(second)["DUQ_NODE_KEY"]; again != key {
		t.Errorf("DUQ_NODE_KEY is %q after the second run, want the first %q", again, key)
	}
}

func TestTheEdgeIsInTheStackWhenDuqServesTheAddress(t *testing.T) {
	t.Parallel()
	runtime, executable, _ := engines(t)
	existing := installation(runtime, "", filepath.Join(withExecutable(t, executable), executable))
	existing["DUQ_PUBLIC_URL"] = "https://duq.example"
	existing["DUQ_PUBLIC_HOST"] = ""
	existing["DUQ_PUBLIC_EDGE"] = "true"
	o := Options{Screen: &menu{}, Env: func(string) (string, bool) { return "", false }}
	text, err := configure(t.Context(), o, existing)
	if err != nil {
		t.Fatal(err)
	}
	values := parseEnv(text)
	if values["COMPOSE_PROFILES"] != "runtime,edge" || values["DUQ_PUBLIC_HOST"] != "duq.example" {
		t.Errorf("COMPOSE_PROFILES is %q and DUQ_PUBLIC_HOST %q, want runtime,edge and duq.example",
			values["COMPOSE_PROFILES"], values["DUQ_PUBLIC_HOST"])
	}
}
