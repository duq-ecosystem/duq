package antigravity

import (
	"bufio"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/creack/pty"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// What the CLI shows on the owner's terminal: its question of the code, the link it prints before it, and the line
// with which it names why it did not sign in.
const (
	codeQuestion = "Paste the authorization code"
	refusalMark  = "Error: "
)

// linkText matches the link the CLI prints.
var linkText = regexp.MustCompile(`https://\S+`)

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

// TestTheInstalledCLISignsInOnTheOwnersTerminal installs the Antigravity CLI with the adapter's installer command, as
// the installer does, so that the CLI under test is the one an installation gets at the time of the run. It runs the
// adapter's sign-in with a pseudo-terminal as the owner's terminal, reads that terminal until the CLI asks for the code,
// types a made-up code there as the owner would, and requires the CLI's refusal on that terminal, a failed sign-in and
// a runtime that is still signed out. It completes no sign-in and needs no account.
func TestTheInstalledCLISignsInOnTheOwnersTerminal(t *testing.T) {
	setup := Adapter().Setup
	home := t.TempDir()
	install := exec.CommandContext(t.Context(), "sh", "-c", setup.Install)
	install.Env = append(os.Environ(), "HOME="+home)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("sh -c %q: %v\n%s", setup.Install, err, out)
	}
	owner, terminal := ownersTerminal(t)

	cfg := engine.Config{Command: filepath.Join(home, setup.Executable), Dir: t.TempDir()}
	ended := make(chan error, 1)
	go func() {
		ended <- Login(t.Context(), cfg, nil, engine.Terminal{In: terminal, Out: terminal, Err: terminal})
	}()

	shown := bufio.NewReader(owner)
	before := readUntil(t, shown, codeQuestion)
	if _, err := io.WriteString(owner, "madeupcode\r"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, shown, refusalMark)
	go io.Copy(io.Discard, shown) //nolint:errcheck // it ends when the owner's side is closed
	if err := <-ended; err == nil {
		t.Error("the sign-in with a made-up code succeeded")
	}
	signedIn, err := SignedIn(t.Context(), cfg)
	if err != nil || signedIn {
		t.Errorf("the status after a made-up code is signed in %v, %v; want signed out", signedIn, err)
	}

	link := linkText.FindString(before)
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "accounts.google.com" || u.Path != "/o/oauth2/auth" {
		t.Fatalf("the link %q is not a Google authorization address", link)
	}
	redirect, err := url.Parse(u.Query().Get("redirect_uri"))
	if err != nil || redirect.Host != "antigravity.google" {
		t.Errorf("the link %q does not return to antigravity.google", link)
	}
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
