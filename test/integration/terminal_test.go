package integration

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/term"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/claude"
)

// TestTheTerminalsLateReplyReachesTheNextReader runs the Claude adapter's sign-in with the shell as its runtime, so that
// what it runs on the pseudo-terminal of the sign-in is a script that sends a query to the terminal and exits: the
// shell runs the file named by its argument setup-token in the runtime's working directory. A terminal answers a query
// by typing its reply. When the program that sent the query has exited before the reply arrives, the reply is the next
// reader's to read: the sign-in no longer reads the owner's terminal.
func TestTheTerminalsLateReplyReachesTheNextReader(t *testing.T) {
	t.Parallel()
	const query, reply = "\033[c", "\033[?61;1;21;22c"
	dir := t.TempDir()
	work := filepath.Join(dir, "claude", "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "setup-token"), []byte(`printf '\033[c'`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	owner, terminal := ownersTerminal(t)
	shown := bufio.NewReader(owner)
	queried := make(chan error, 1)
	go func() {
		var seen strings.Builder
		for !strings.Contains(seen.String(), query) {
			b, err := shown.ReadByte()
			if err != nil {
				queried <- err
				return
			}
			seen.WriteByte(b)
		}
		queried <- nil
		// What follows the query is read off, so that writes to the owner's terminal do not block.
		io.Copy(io.Discard, shown) //nolint:errcheck,gosec // G104: its only error is the read of the owner's side closed when the test ends
	}()
	cfg := engineadapter.Config{Place: engineadapter.Place{Command: "/bin/sh", Dir: dir}}
	if err := claude.Login(t.Context(), cfg, nil, engineadapter.Terminal{In: terminal, Out: terminal, Err: terminal}); err == nil {
		t.Error("claude.Login with a runtime that printed no token = nil; want an error")
	}
	if err := <-queried; err != nil {
		t.Fatalf("the owner's terminal ended without the query: %v", err)
	}

	if _, err := owner.WriteString(reply); err != nil {
		t.Fatal(err)
	}
	state, err := term.MakeRaw(int(terminal.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := term.Restore(int(terminal.Fd()), state); err != nil {
			t.Error(err)
		}
	}()
	read := make([]byte, len(reply))
	if _, err := io.ReadFull(terminal, read); err != nil {
		t.Fatal(err)
	}
	if string(read) != reply {
		t.Errorf("io.ReadFull of the terminal after claude.Login = %q; want the terminal's reply %q", read, reply)
	}
}
