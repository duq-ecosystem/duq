package claude

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/vito/midterm"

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
	t.Parallel()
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

func TestTheOutputStopsReachingTheTerminalAtTheToken(t *testing.T) {
	t.Parallel()
	const shown = "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAA_BB-CC"
	chunks := []string{
		"\033[2J\033[HBrowser didn't open? Use the url below to sign in:\r\n\r\nhttps://claude.ai/oauth/authorize?code=true\r\n",
		"\033[2J\033[H\033[33m" + shown + "\033[39m\r\n",
		"\033[2GStore\033[8Gthis token securely.\033]0;claude\007\0337\033]8;;\033\\done\033[3",
		"9m\r\n\033[?25h",
	}
	var out strings.Builder
	screen := midterm.NewTerminal(24, 80)
	w := &untilToken{out: &out, screen: screen}
	for _, chunk := range chunks {
		if n, err := w.Write([]byte(chunk)); err != nil || n != len(chunk) {
			t.Fatalf("Write(%q) = %d, %v", chunk, n, err)
		}
	}
	want := chunks[0] + "\033[2J\033[H\033[33m\033[39m" + "\033[2G\033[8G\033]0;claude\007\0337\033]8;;\033\\\033[39m" + "\033[?25h"
	if out.String() != want {
		t.Errorf("the terminal received %q, want %q", out.String(), want)
	}
	rows := make([]string, 0, len(screen.Content))
	for _, row := range screen.Content {
		rows = append(rows, string(row))
	}
	if got, ok := printedToken(rows); !ok || got != shown {
		t.Errorf("the token taken off the screen is %q, want %q", got, shown)
	}
}

func TestNoTokenIsReadWhereTheCLIPrintedNone(t *testing.T) {
	t.Parallel()
	if token, ok := printedToken([]string{" Paste code here if prompted >", ""}); ok {
		t.Fatalf("printedToken returned %q where the CLI printed no token", token)
	}
}

func TestTheSignInWithoutATerminalFailsAtOnce(t *testing.T) {
	t.Parallel()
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

func TestTheAdapterHasARuntime(t *testing.T) {
	t.Parallel()
	if !Adapter().Runtime {
		t.Error("the adapter does not state that it starts a runtime")
	}
}

func TestControlSequencesKeepTheirIntermediateBytesAndStrings(t *testing.T) {
	t.Parallel()
	output := "text\033(Bmore\033_Gi=31,a=q;AAAA\033\\tail\033Pq#0\033\\end\033#8"
	sequences, cut := controlSequences([]byte(output))
	want := "\033(B\033_Gi=31,a=q;AAAA\033\\\033Pq#0\033\\\033#8"
	if string(sequences) != want || cut != nil {
		t.Errorf("controlSequences(%q) = %q, %q; want %q, nil", output, sequences, cut, want)
	}
}

func TestATokenBrokenInsideItsPrefixIsReadWhole(t *testing.T) {
	t.Parallel()
	// On a terminal 40 columns wide the CLI's line wraps the token after "sk-ant-oa".
	frame := "\033[2GPaste code here if prompted >\r\n" +
		"Your OAuth token (valid for 1 yr): sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA_BB-CC\r\n\r\n" +
		"\033[2GStore\033[8Gthis\033[13Gtoken\033[19Gsecurely.\r\n"
	token, ok := printedToken(drawn(t, frame, 24, 40))
	if want := "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA_BB-CC"; !ok || token != want {
		t.Fatalf("the token read off the screen is %q, %v; want %q", token, ok, want)
	}
}

func TestATokenTheCLIClearsBeforeItExitsIsKept(t *testing.T) {
	t.Parallel()
	const shown = "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAA_BB-CC"
	var out strings.Builder
	w := &untilToken{out: &out, screen: midterm.NewTerminal(24, 80)}
	for _, chunk := range []string{"\033[2J\033[H" + shown + "\r\nStore this token securely.\r\n", "\033[2J\033[Hdone\r\n"} {
		if _, err := w.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if w.token != shown {
		t.Errorf("the token kept is %q, want %q", w.token, shown)
	}
}
