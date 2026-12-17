package claude

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/vito/midterm"
	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// drawn returns the rows of a screen of rows × cols on which written was drawn.
func drawn(t *testing.T, written string, rows, cols int) []string {
	t.Helper()
	screen := midterm.NewTerminal(rows, cols)
	if _, err := screen.Write([]byte(written)); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(screen.Content))
	for _, row := range screen.Content {
		out = append(out, string(row))
	}
	return out
}

func TestTheTokenIsReadOffTheScreenTheCLILeaves(t *testing.T) {
	// What the CLI draws on a terminal 40 columns wide: an earlier frame, then over it the frame with the token
	// broken into rows, the words of a sentence placed by column, and a cell it does not draw again.
	frame := "\033[2GPaste code here if prompted >\r\n\033[1A\033[2K\033[1G" +
		"\033[2GYour\033[7GOAuth\033[13Gtoken:\r\n\r\n" +
		"\033[33msk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAA\033[39m\r\n" +
		"\033[33mBBBBB\033[1CBB_CC-DD\033[39m\033[6GX\r\n\r\n" +
		"\033[2GStore\033[8Gthis\033[13Gtoken\033[19Gsecurely.\r\n"
	token, ok := printedToken(drawn(t, frame, 24, 40))
	if want := "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAABBBBBXBB_CC-DD"; !ok || token != want {
		t.Fatalf("the token read off the screen is %q, want %q", token, want)
	}
}

func TestNoTokenIsReadWhereTheCLIPrintedNone(t *testing.T) {
	if token, ok := printedToken([]string{" Paste code here if prompted >", ""}); ok {
		t.Fatalf("printedToken returned %q where the CLI printed no token", token)
	}
}

func TestTheSignInWithoutATerminalFailsAtOnce(t *testing.T) {
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cfg := engine.Config{Command: "/nonexistent/claude", Dir: t.TempDir()}
	err = Login(t.Context(), cfg, nil, engine.Terminal{In: in, Out: out, Err: out})
	if closeErr := errors.Join(in.Close(), out.Close()); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, errNoTerminal) {
		t.Fatalf("Login returned %v, want %v without starting the CLI", err, errNoTerminal)
	}
}

func TestTheTerminalsLateReplyReachesTheNextReader(t *testing.T) {
	// A terminal answers a query by typing its reply. When the program that sent the query has exited before the reply
	// arrives, the reply is the next reader's to read: the sign-in no longer reads the owner's terminal.
	const query, reply = "\033[c", "\033[?61;1;21;22c"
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
		io.Copy(io.Discard, shown) //nolint:errcheck,gosec // it ends when the owner's side is closed
	}()
	program := exec.CommandContext(t.Context(), "sh", "-c", `printf '\033[c'`)
	if _, err := onTerminal(program, terminal, terminal); err != nil {
		t.Fatal(err)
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
		t.Fatalf("the next reader of the terminal read %q, want the terminal's reply %q", read, reply)
	}
}
