package claude

import (
	"errors"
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

// envLimit returns the time limit of a sign-in that .env.example holds in the variable.
func envLimit(t *testing.T, variable string) time.Duration {
	t.Helper()
	for line := range strings.Lines(deploy.EnvExample) {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), variable+"=")
		if !ok {
			continue
		}
		seconds, err := strconv.Atoi(value)
		if err != nil {
			t.Fatal(err)
		}
		return time.Duration(seconds) * time.Second
	}
	t.Fatalf(".env.example has no %s", variable)
	return 0
}

// TestTheInstalledCLIShowsItsLinkAndRefusesAMadeUpCode installs the Claude CLI with the adapter's installer command,
// as the installer does, so that the CLI under test is the one an installation gets at the time of the run. It runs
// the adapter's sign-in on it up to the link, types a made-up code of the page's form as the adapter types the owner's,
// and requires the CLI's refusal of it, read as a refusal, within the outcome limit. It completes no sign-in and needs
// no account.
func TestTheInstalledCLIShowsItsLinkAndRefusesAMadeUpCode(t *testing.T) {
	setup := Adapter().Setup
	home := t.TempDir()
	install := exec.CommandContext(t.Context(), "sh", "-c", setup.Install)
	install.Env = append(os.Environ(), "HOME="+home)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("sh -c %q: %v\n%s", setup.Install, err, out)
	}
	cli := filepath.Join(home, setup.Executable)
	reported, err := exec.CommandContext(t.Context(), cli, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	version := strings.Fields(string(reported))
	if len(version) == 0 {
		t.Fatal("the CLI reported no version")
	}

	cfg := engine.Config{Command: cli, Dir: t.TempDir(), SignInLinkTimeout: envLimit(t, "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT")}
	s, link, err := begin(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	named := s.cli()
	_, err = s.outcome(t.Context(), madeUpCode, envLimit(t, "DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT"))
	var refusal engine.Refusal
	if !errors.As(err, &refusal) || !errors.Is(err, errCodeRefused) {
		t.Errorf("the outcome of a made-up code is %v, want the CLI's refusal of it", err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "claude.ai" || u.Path != "/oauth/authorize" || u.RawQuery == "" {
		t.Errorf("the link %q is not a claude.ai authorization address", link)
	}
	if want := "the Claude CLI " + version[0]; named != want {
		t.Errorf("the CLI's screen names %q, want %q", named, want)
	}
}
