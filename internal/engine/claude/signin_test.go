package claude

import (
	"bytes"
	"os"
	"testing"

	"github.com/vito/midterm"
)

// The files of testdata are what "claude setup-token" 2.1.351 wrote on a pseudo-terminal with the adapter's
// environment, with the code of its link replaced by a made-up one: up to its field of the code on a terminal of
// 40 × 70, and, on a terminal of 40 × 120, up to its answer to a code it refused.

// recorded returns the bytes of the file of testdata.
func recorded(t *testing.T, name string) []byte {
	t.Helper()
	written, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return written
}

// drawn returns the rows of a screen of rows × cols on which written was drawn.
func drawn(t *testing.T, written []byte, rows, cols int) []string {
	t.Helper()
	screen := midterm.NewTerminal(rows, cols)
	if _, err := screen.Write(written); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(screen.Content))
	for _, row := range screen.Content {
		out = append(out, string(row))
	}
	return out
}

// recordedLink is the link of the recorded files.
const recordedLink = "https://claude.ai/oauth/authorize?IAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABBBBBBBB"

func TestLinkIsTheWholeTargetOfTheCLIsHyperlinkOnANarrowTerminal(t *testing.T) {
	link, ok := hyperlink(recorded(t, "setup-token-70-columns.out"))
	if !ok || link != recordedLink {
		t.Errorf("hyperlink returned %q and %v, want %q", link, ok, recordedLink)
	}
}

func TestLinkEndedByStringTerminatorIsRead(t *testing.T) {
	link, ok := hyperlink([]byte("\x1b]8;id=1;" + recordedLink + "\x1b\\text\x1b]8;;\x1b\\"))
	if !ok || link != recordedLink {
		t.Errorf("hyperlink returned %q and %v, want %q", link, ok, recordedLink)
	}
}

func TestNoLinkBeforeTheHyperlinkIsWhole(t *testing.T) {
	written := recorded(t, "setup-token-70-columns.out")
	end := bytes.Index(written, []byte(recordedLink)) + len(recordedLink)
	if link, ok := hyperlink(written[:end]); ok {
		t.Errorf("hyperlink read %q off a sequence without its terminator", link)
	}
}

func TestRefusalOfTheCodeIsReadOffTheScreen(t *testing.T) {
	want := "That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in " +
		"attempt. Sign in again to get a new code."
	text, ok := refusal(drawn(t, recorded(t, "setup-token-refused.out"), 40, 120))
	if !ok || text != want {
		t.Errorf("refusal returned %q and %v, want %q", text, ok, want)
	}
}

func TestScreenWithTheLinkHoldsNoRefusal(t *testing.T) {
	if text, ok := refusal(drawn(t, recorded(t, "setup-token-70-columns.out"), 40, 70)); ok {
		t.Errorf("refusal read %q off the screen with the link", text)
	}
}
