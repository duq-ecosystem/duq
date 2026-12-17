package claude

import (
	"github.com/duq-ecosystem/duq/internal/engine"

	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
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

// fakeClock is the time of a sign-in in a test: it records the limits it is given, and its channel fires when the test
// sends on it.
type fakeClock struct {
	limits []time.Duration
	fire   chan time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{fire: make(chan time.Time, 1)}
}

func (c *fakeClock) after(limit time.Duration) <-chan time.Time {
	c.limits = append(c.limits, limit)
	return c.fire
}

// passed fires the limit.
func (c *fakeClock) passed() {
	c.fire <- time.Time{}
}

// recordedSignIn returns a sign-in of a terminal of 40 × 120 that holds written as the CLI's output, on the time of
// clock. It has no process: what is tested is how it reads the output it holds.
func recordedSignIn(t *testing.T, written []byte, clock *fakeClock) *signIn {
	t.Helper()
	s := &signIn{
		screen:  midterm.NewTerminal(40, 120),
		changed: make(chan struct{}, 1),
		ended:   make(chan struct{}),
		after:   clock.after,
	}
	if _, err := s.Write(written); err != nil {
		t.Fatal(err)
	}
	return s
}

// beforeLink is the recorded output up to its first hyperlink.
func beforeLink(t *testing.T) []byte {
	t.Helper()
	written := recorded(t, "setup-token-70-columns.out")
	return written[:bytes.Index(written, []byte("\x1b]8;"))]
}

func TestTheWaitForTheLinkStopsAtItsLimit(t *testing.T) {
	clock := newFakeClock()
	s := recordedSignIn(t, beforeLink(t), clock)
	clock.passed()
	_, err := s.link(t.Context(), 30*time.Second)
	want := "the Claude CLI 2.1.351 showed no sign-in link within 30 seconds: " +
		"the output of the installed Claude CLI is not what Duq expects; the CLI's screen: Welcome to Claude Code v2.1.351 | "
	if err == nil || !strings.HasPrefix(err.Error(), want) || !errors.Is(err, errUnexpectedOutput) {
		t.Errorf("link returned %v, want it to start with %q", err, want)
	}
	if !slices.Equal(clock.limits, []time.Duration{30 * time.Second}) {
		t.Errorf("the limits given were %v, want [30s]", clock.limits)
	}
}

func TestALinkWithinTheLimitIsTaken(t *testing.T) {
	s := recordedSignIn(t, recorded(t, "setup-token-70-columns.out"), newFakeClock())
	link, err := s.link(t.Context(), 30*time.Second)
	if err != nil || link != recordedLink {
		t.Errorf("link returned %q and %v, want %q", link, err, recordedLink)
	}
}

// madeUpCode has the form of the code of the sign-in page: two parts joined by "#".
var madeUpCode = strings.Repeat("Q", 45) + "#" + strings.Repeat("C", 37) + "XYZXYZ"

// maskedField is how the CLI 2.1.351 draws madeUpCode in its field: masked but for its last six characters.
var maskedField = "\x1b[3C" + strings.Repeat("*", 83) + "XYZXYZ"

// typedTo gives s a pipe as its terminal and returns the end that reads what is typed to it.
func typedTo(t *testing.T, s *signIn) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(r.Close(), w.Close()); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	})
	s.terminal = w
	return r
}

// typed reads n bytes typed to the terminal.
func typed(t *testing.T, r io.Reader, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type outcomeOf struct {
	token string
	err   error
}

// submitted starts the outcome of madeUpCode on s with the limit of 120 seconds.
func submitted(t *testing.T, s *signIn) <-chan outcomeOf {
	t.Helper()
	done := make(chan outcomeOf, 1)
	go func() {
		token, err := s.outcome(t.Context(), madeUpCode, 120*time.Second)
		done <- outcomeOf{token, err}
	}()
	return done
}

func TestTheCodeIsTypedWithoutEnterUntilTheCLIDrawsAfterIt(t *testing.T) {
	clock := newFakeClock()
	s := recordedSignIn(t, recorded(t, "setup-token-70-columns.out"), clock)
	r := typedTo(t, s)
	clock.passed()
	got := <-submitted(t, s)
	if !errors.Is(got.err, errUnexpectedOutput) {
		t.Errorf("outcome returned %v, want the error of its limit", got.err)
	}
	if err := s.terminal.Close(); err != nil {
		t.Fatal(err)
	}
	all, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if string(all) != madeUpCode {
		t.Errorf("typed %q, want the code alone, without Enter", all)
	}
	if !slices.Equal(clock.limits, []time.Duration{120 * time.Second}) {
		t.Errorf("the limits given were %v, want [2m0s]", clock.limits)
	}
}

func TestEnterFollowsTheCLIsDrawingOfTheCode(t *testing.T) {
	s := recordedSignIn(t, recorded(t, "setup-token-70-columns.out"), newFakeClock())
	r := typedTo(t, s)
	done := submitted(t, s)
	if code := typed(t, r, len(madeUpCode)); code != madeUpCode {
		t.Fatalf("typed %q, want the code", code)
	}
	if _, err := s.Write([]byte(maskedField)); err != nil {
		t.Fatal(err)
	}
	if enter := typed(t, r, 1); enter != "\r" {
		t.Fatalf("typed %q after the CLI drew the code, want Enter", enter)
	}
	if _, err := s.Write(recorded(t, "setup-token-refused.out")); err != nil {
		t.Fatal(err)
	}
	got := <-done
	var refusal engine.Refusal
	if !errors.As(got.err, &refusal) || !errors.Is(got.err, errCodeRefused) {
		t.Fatalf("outcome returned %v, want the refusal of the code", got.err)
	}
}

func TestTheOutcomeLimitErrorCarriesTheMaskedScreen(t *testing.T) {
	clock := newFakeClock()
	s := recordedSignIn(t, recorded(t, "setup-token-70-columns.out"), clock)
	r := typedTo(t, s)
	done := submitted(t, s)
	typed(t, r, len(madeUpCode))
	if _, err := s.Write([]byte(maskedField)); err != nil {
		t.Fatal(err)
	}
	typed(t, r, 1)
	clock.passed()
	err := (<-done).err
	want := "the Claude CLI 2.1.351 showed neither a token nor a refusal of the code within 120 seconds: " +
		"the output of the installed Claude CLI is not what Duq expects; the CLI's screen: "
	if err == nil || !strings.HasPrefix(err.Error(), want) || !errors.Is(err, errUnexpectedOutput) {
		t.Fatalf("outcome returned %v, want it to start with %q", err, want)
	}
	t.Logf("the error: %v", err)
	for _, shown := range []string{"Paste code here if prompted", "[masked]"} {
		if !strings.Contains(err.Error(), shown) {
			t.Errorf("the error does not hold %q", shown)
		}
	}
	for _, hidden := range []string{"QQQQ", "XYZ", "IAAAA"} {
		if strings.Contains(err.Error(), hidden) {
			t.Errorf("the error holds %q", hidden)
		}
	}
}

func TestATokenOnTheScreenIsMasked(t *testing.T) {
	shown := masked([]string{"", "  Your OAuth token:  ", "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAA_BB-CC", ""})
	if want := "Your OAuth token: | [masked]"; shown != want {
		t.Errorf("masked returned %q, want %q", shown, want)
	}
}

func TestACLIWithoutAVersionOnItsScreenIsNamedWithoutOne(t *testing.T) {
	clock := newFakeClock()
	s := recordedSignIn(t, []byte("Sign in\r\n"), clock)
	clock.passed()
	_, err := s.link(t.Context(), 30*time.Second)
	if err == nil || !strings.HasPrefix(err.Error(), "the Claude CLI showed no sign-in link within 30 seconds: ") {
		t.Errorf("link returned %v, want the error without a version", err)
	}
}

func TestSigninReadsTheTokenOffTheScreenTheCLILeaves(t *testing.T) {
	// What the CLI draws on a terminal 40 columns wide: an earlier frame, then over it the frame with the token
	// broken into rows, the words of a sentence placed by column, and a cell it does not draw again.
	frame := `\033[2GPaste code here if prompted >\r\n\033[1A\033[2K\033[1G` +
		`\033[2GYour\033[7GOAuth\033[13Gtoken:\r\n\r\n` +
		`\033[33msk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAA\033[39m\r\n` +
		`\033[33mBBBBB\033[1CBB_CC-DD\033[39m\033[6GX\r\n\r\n` +
		`\033[2GStore\033[8Gthis\033[13Gtoken\033[19Gsecurely.\r\n`
	s, err := startSignIn(exec.CommandContext(t.Context(), "printf", frame), &pty.Winsize{Rows: 24, Cols: 40})
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.token(t.Context(), newFakeClock().after(120*time.Second))
	if err := errors.Join(err, s.close()); err != nil {
		t.Fatal(err)
	}
	if want := "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAABBBBBXBB_CC-DD"; token != want {
		t.Fatalf("the token read off the screen is %q, want %q", token, want)
	}
}

func TestSigninFindsNoTokenWhereTheCLIPrintedNone(t *testing.T) {
	if token, ok := printedToken([]string{" Paste code here if prompted >", ""}); ok {
		t.Fatalf("printedToken returned %q where the CLI printed no token", token)
	}
}

func TestARefusedCodeEndsTheAttemptAsARefusal(t *testing.T) {
	clock := newFakeClock()
	s := recordedSignIn(t, recorded(t, "setup-token-refused.out"), clock)
	_, err := s.token(t.Context(), clock.after(120*time.Second))
	var refusal engine.Refusal
	if !errors.As(err, &refusal) || !errors.Is(err, errCodeRefused) {
		t.Fatalf("token returned %v, want the refusal of the code", err)
	}
}
