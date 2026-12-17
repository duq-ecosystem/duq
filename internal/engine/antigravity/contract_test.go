package antigravity

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// linkLimit returns the link limit of a sign-in that .env.example holds.
func linkLimit(t *testing.T) time.Duration {
	t.Helper()
	for line := range strings.Lines(deploy.EnvExample) {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT=")
		if !ok {
			continue
		}
		seconds, err := strconv.Atoi(value)
		if err != nil {
			t.Fatal(err)
		}
		return time.Duration(seconds) * time.Second
	}
	t.Fatal(".env.example has no DUQ_ENGINE_SIGNIN_LINK_TIMEOUT")
	return 0
}

// TestTheInstalledCLIShowsItsSignInLink installs the Antigravity CLI with the adapter's installer command, as the
// installer does, so that the CLI under test is the one an installation gets at the time of the run. It runs the
// adapter's sign-in on it up to the link, then stops the CLI: it types no code, completes no sign-in and needs no
// account.
func TestTheInstalledCLIShowsItsSignInLink(t *testing.T) {
	setup := Adapter().Setup
	home := t.TempDir()
	install := exec.CommandContext(t.Context(), "sh", "-c", setup.Install)
	install.Env = append(os.Environ(), "HOME="+home)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("sh -c %q: %v\n%s", setup.Install, err, out)
	}
	cfg := engine.Config{Command: filepath.Join(home, setup.Executable), Dir: t.TempDir(), SignInLinkTimeout: linkLimit(t)}
	s, link, err := begin(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "accounts.google.com" || u.Path != "/o/oauth2/auth" {
		t.Fatalf("the link %q is not a Google authorization address", link)
	}
	redirect, err := url.Parse(u.Query().Get("redirect_uri"))
	if err != nil || redirect.Host != "antigravity.google" {
		t.Errorf("the link %q does not return to antigravity.google", link)
	}
}
