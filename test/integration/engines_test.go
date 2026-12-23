package integration

import (
	"bufio"
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/creack/pty"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/antigravity"
	"github.com/duq-ecosystem/duq/internal/engine/claude"
)

// ownersTerminal opens a pseudo-terminal of 50 × 200 and returns its two sides: the one the owner looks at and types
// into, and the terminal a program is given. Both are closed when the test ends.
func ownersTerminal(t *testing.T) (owner, terminal *os.File) {
	t.Helper()
	owner, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := terminal.Close(); err != nil {
			t.Error(err)
		}
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := pty.Setsize(terminal, &pty.Winsize{Rows: 50, Cols: 200}); err != nil {
		t.Fatal(err)
	}
	return owner, terminal
}

// installed installs the runtime of setup with its installer command, as the installer does, into a home of its own,
// and returns the path of its executable.
func installed(t *testing.T, setup engineadapter.Setup) string {
	t.Helper()
	home := t.TempDir()
	install := exec.CommandContext(t.Context(), "sh", "-c", setup.Install) //nolint:gosec // G204: the runtime's install script is the adapter's own.
	install.Env = append(os.Environ(), "HOME="+home)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("sh -c %q: %v\n%s", setup.Install, err, out)
	}
	return filepath.Join(home, setup.Executable)
}

// readUntil reads what the owner's terminal shows until text appears, and returns what it read before text.
func readUntil(t *testing.T, shown *bufio.Reader, text string) string {
	t.Helper()
	var seen strings.Builder
	for {
		if before, found := strings.CutSuffix(seen.String(), text); found {
			return before
		}
		b, err := shown.ReadByte()
		if err != nil {
			t.Fatalf("the owner's terminal ended without %q: %v; it showed %q", text, err, seen.String())
		}
		seen.WriteByte(b)
	}
}

// TestTheInstalledClaudeCLIShowsItsSignInOnTheOwnersTerminal installs the Claude CLI with the adapter's installer
// command, so that the CLI under test is the one an installation gets at the time of the run. It runs the adapter's
// sign-in with a pseudo-terminal as the owner's terminal, reads that terminal until the CLI's link appears on it, then
// stops the sign-in: it types no code, completes no sign-in and needs no account.
// Pipeline: The vendors' installed CLIs are still checked on every push.
// Pipeline: The installed Claude CLI shows its sign-in on the owner's terminal.
func TestTheInstalledClaudeCLIShowsItsSignInOnTheOwnersTerminal(t *testing.T) {
	t.Parallel()
	command := installed(t, claude.Adapter().Setup)
	owner, terminal := ownersTerminal(t)

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	cfg := engineadapter.Config{Place: engineadapter.Place{Command: command, Dir: t.TempDir()}}
	ended := make(chan error, 1)
	go func() {
		ended <- claude.RuntimeSignIn(ctx, cfg, engineadapter.Terminal{In: terminal, Out: terminal, Err: terminal})
	}()

	shown := bufio.NewReader(owner)
	readUntil(t, shown, "https://claude.ai/oauth/authorize?")
	// What the CLI draws until it stops is read off, so that its writes to the owner's terminal do not block.
	go io.Copy(io.Discard, shown) //nolint:errcheck // its only error is the read of the owner's side closed when the test ends
	stop()
	if err := <-ended; err == nil {
		t.Error("claude.RuntimeSignIn stopped at the CLI's link = nil; want an error")
	}
}

// TestTheInstalledAntigravityCLISignsInOnTheOwnersTerminal installs the Antigravity CLI with the adapter's installer
// command. It runs the adapter's sign-in with a pseudo-terminal as the owner's terminal, reads that terminal until the
// CLI asks for the code, types a made-up code there as the owner would, and requires the CLI's refusal on that
// terminal, a failed sign-in and a runtime that is still signed out. It completes no sign-in and needs no account.
// Pipeline: The installed Antigravity CLI signs in on the owner's terminal.
func TestTheInstalledAntigravityCLISignsInOnTheOwnersTerminal(t *testing.T) {
	t.Parallel()
	command := installed(t, antigravity.Adapter().Setup)
	owner, terminal := ownersTerminal(t)

	cfg := engineadapter.Config{Place: engineadapter.Place{Command: command, Dir: t.TempDir()}}
	ended := make(chan error, 1)
	go func() {
		ended <- antigravity.RuntimeSignIn(t.Context(), cfg, engineadapter.Terminal{In: terminal, Out: terminal, Err: terminal})
	}()

	shown := bufio.NewReader(owner)
	before := readUntil(t, shown, "Paste the authorization code")
	if _, err := io.WriteString(owner, "madeupcode\r"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, shown, "Error: ")
	go io.Copy(io.Discard, shown) //nolint:errcheck // its only error is the read of the owner's side closed when the test ends
	if err := <-ended; err == nil {
		t.Error("antigravity.RuntimeSignIn with a made-up code = nil; want an error")
	}
	signedIn, err := antigravity.SignedIn(t.Context(), cfg)
	if err != nil || signedIn {
		t.Errorf("antigravity.SignedIn after a made-up code = %v, %v; want false, nil", signedIn, err)
	}

	link := regexp.MustCompile(`https://\S+`).FindString(before)
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "accounts.google.com" || u.Path != "/o/oauth2/auth" {
		t.Fatalf("antigravity.RuntimeSignIn showed the link %q (%v); want an address of https://accounts.google.com/o/oauth2/auth", link, err)
	}
	redirect, err := url.Parse(u.Query().Get("redirect_uri"))
	if err != nil || redirect.Host != "antigravity.google" {
		t.Errorf("antigravity.RuntimeSignIn showed the link %q whose redirect_uri is %v (%v); want one on antigravity.google", link, redirect, err)
	}
}
