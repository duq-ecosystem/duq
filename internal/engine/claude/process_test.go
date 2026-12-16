package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/creack/pty"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s"}`), &line); err != nil {
		t.Fatal(err)
	}
	if _, err := line.outcome(""); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("outcome returned %v, want %v", err, engine.ErrNoUsage)
	}
}

// ownerTerminal returns a terminal 40 columns wide for a sign-in to run on.
func ownerTerminal(t *testing.T) *os.File {
	t.Helper()
	master, owner, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(owner.Close(), master.Close()); err != nil {
			t.Error(err)
		}
	})
	if err := pty.Setsize(owner, &pty.Winsize{Rows: 24, Cols: 40}); err != nil {
		t.Fatal(err)
	}
	return owner
}

func TestSigninReadsTheTokenOffTheScreenTheCLILeaves(t *testing.T) {
	// What the CLI draws on a terminal 40 columns wide: an earlier frame, then over it the frame with the token
	// broken into rows, the words of a sentence placed by column, and a cell it does not draw again.
	frame := `\033[2GPaste code here if prompted >\r\n\033[1A\033[2K\033[1G` +
		`\033[2GYour\033[7GOAuth\033[13Gtoken:\r\n\r\n` +
		`\033[33msk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAA\033[39m\r\n` +
		`\033[33mBBBBB\033[1CBB_CC-DD\033[39m\033[6GX\r\n\r\n` +
		`\033[2GStore\033[8Gthis\033[13Gtoken\033[19Gsecurely.\r\n`
	var shown bytes.Buffer
	rows, err := onTerminal(exec.CommandContext(t.Context(), "printf", frame), ownerTerminal(t), &shown)
	if err != nil {
		t.Fatal(err)
	}
	token, ok := printedToken(rows)
	if want := "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAABBBBBXBB_CC-DD"; !ok || token != want {
		t.Fatalf("printedToken returned %q, %v; want %q", token, ok, want)
	}
	if !strings.Contains(shown.String(), "sk-ant-oat01-") {
		t.Fatalf("the owner's terminal was shown %q, without what the CLI printed", shown.String())
	}
}

func TestSigninFindsNoTokenWhereTheCLIPrintedNone(t *testing.T) {
	if token, ok := printedToken([]string{" Paste code here if prompted >", ""}); ok {
		t.Fatalf("printedToken returned %q where the CLI printed no token", token)
	}
}

func TestSigninNeedsATerminal(t *testing.T) {
	err := Login(t.Context(), engine.Config{}, engine.Stdio{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard})
	if !errors.Is(err, errNoTerminal) {
		t.Fatalf("Login returned %v, want %v", err, errNoTerminal)
	}
}

// exitLog returns a configuration whose log is written to the returned buffer.
func exitLog() (engine.Config, *bytes.Buffer) {
	var log bytes.Buffer
	return engine.Config{Log: slog.New(slog.NewJSONHandler(&log, nil))}, &log
}

func TestEngineDoesNotReportAnExitItAskedFor(t *testing.T) {
	cfg, log := exitLog()
	closed, err := launch(cfg, exec.CommandContext(t.Context(), "cat"))
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.close(); err != nil {
		t.Fatal(err)
	}
	stopped, err := launch(cfg, exec.CommandContext(t.Context(), "cat"))
	if err != nil {
		t.Fatal(err)
	}
	if err := stopped.stop(); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Fatalf("the log holds %q after a close and a stop", log.String())
	}
}

func TestEngineReportsAnExitItDidNotAskFor(t *testing.T) {
	cfg, log := exitLog()
	p, err := launch(cfg, exec.CommandContext(t.Context(), "true"))
	if err != nil {
		t.Fatal(err)
	}
	<-p.exited
	if err := p.stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), `"msg":"engine exited"`) {
		t.Fatalf("the log holds %q, without the exit", log.String())
	}
}
