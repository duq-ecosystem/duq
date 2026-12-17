package claude

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/creack/pty"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// signInLink is how the link of the CLI's sign-in starts.
const signInLink = "https://claude.ai/oauth/authorize?"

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

// TestTheInstalledCLIShowsItsSignInOnTheOwnersTerminal installs the Claude CLI with the adapter's installer command, as
// the installer does, so that the CLI under test is the one an installation gets at the time of the run. It runs the
// adapter's sign-in with a pseudo-terminal as the owner's terminal, reads that terminal until the CLI's link appears on
// it, then stops the sign-in: it types no code, completes no sign-in and needs no account.
func TestTheInstalledCLIShowsItsSignInOnTheOwnersTerminal(t *testing.T) {
	setup := Adapter().Setup
	home := t.TempDir()
	install := exec.CommandContext(t.Context(), "sh", "-c", setup.Install)
	install.Env = append(os.Environ(), "HOME="+home)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("sh -c %q: %v\n%s", setup.Install, err, out)
	}
	owner, terminal := ownersTerminal(t)

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	cfg := engine.Config{Command: filepath.Join(home, setup.Executable), Dir: t.TempDir()}
	ended := make(chan error, 1)
	go func() {
		ended <- Login(ctx, cfg, nil, engine.Terminal{In: terminal, Out: terminal, Err: terminal})
	}()

	shown := bufio.NewReader(owner)
	var seen strings.Builder
	for !strings.Contains(seen.String(), signInLink) {
		b, err := shown.ReadByte()
		if err != nil {
			t.Fatalf("the owner's terminal ended without the link %s: %v; it showed %q", signInLink, err, seen.String())
		}
		seen.WriteByte(b)
	}
	// What the CLI draws until it stops is read off, so that its writes to the owner's terminal do not block.
	go io.Copy(io.Discard, shown) //nolint:errcheck // it ends when the owner's side is closed
	stop()
	if err := <-ended; err == nil {
		t.Error("the sign-in stopped at the CLI's link succeeded")
	}
}
