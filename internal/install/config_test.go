package install

import (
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
	existing["DUQ_ENGINE"] = "native"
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
