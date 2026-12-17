package antigravity

import (
	"github.com/duq-ecosystem/duq/internal/engine"

	"bytes"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

// The files of testdata are what "agy login --no-browser" 1.5.32 wrote on a pseudo-terminal of 40 × 120 with a fresh
// home directory: up to its question for the code, and up to its answer to a made-up code.

// recorded returns the bytes of the file of testdata.
func recorded(t *testing.T, name string) []byte {
	t.Helper()
	written, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return written
}

// fakeClock is the time of a sign-in in a test: a limit passes when the test says so.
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

// recordedSignIn returns a sign-in that holds written as the CLI's output, on the time of clock; ended says that the
// CLI's output has ended. It has no process: what is tested is how it reads the output it holds.
func recordedSignIn(t *testing.T, written []byte, clock *fakeClock, ended bool) *signIn {
	t.Helper()
	s := &signIn{changed: make(chan struct{}, 1), ended: make(chan struct{}), after: clock.after}
	if _, err := s.Write(written); err != nil {
		t.Fatal(err)
	}
	if ended {
		close(s.ended)
	}
	return s
}

func TestTheLinkIsTakenOnceTheCLIAsksForTheCode(t *testing.T) {
	written := recorded(t, "login-no-browser.out")
	s := recordedSignIn(t, written, newFakeClock(), false)
	link, err := s.link(t.Context(), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(written, []byte("https://"))
	want := string(written[start : start+bytes.IndexAny(written[start:], "\r\n")])
	if link != want {
		t.Errorf("link returned %q, want %q", link, want)
	}
}

func TestTheWaitForTheAntigravityLinkStopsAtItsLimit(t *testing.T) {
	written := recorded(t, "login-no-browser.out")
	clock := newFakeClock()
	s := recordedSignIn(t, written[:bytes.Index(written, []byte(codePrompt))], clock, false)
	clock.passed()
	_, err := s.link(t.Context(), 30*time.Second)
	want := "the Antigravity CLI showed no sign-in link within 30 seconds: " +
		"the output of the installed Antigravity CLI is not what Duq expects"
	if err == nil || err.Error() != want || !errors.Is(err, errUnexpectedOutput) {
		t.Errorf("link returned %v, want %q", err, want)
	}
	if !slices.Equal(clock.limits, []time.Duration{30 * time.Second}) {
		t.Errorf("the limits given were %v, want [30s]", clock.limits)
	}
}

func TestARefusedAntigravityCodeIsNamedWithTheCLIsText(t *testing.T) {
	text, ok := refusal(recorded(t, "login-refused.out"))
	want := `token exchange failed: oauth2: "invalid_grant" "Malformed auth code."`
	if !ok || text != want {
		t.Errorf("refusal returned %q and %v, want %q", text, ok, want)
	}
}

func TestTheWaitForTheAntigravityOutcomeStopsAtItsLimit(t *testing.T) {
	clock := newFakeClock()
	s := recordedSignIn(t, recorded(t, "login-no-browser.out"), clock, false)
	clock.passed()
	err := s.outcome(t.Context(), 120*time.Second)
	want := "the Antigravity CLI showed no outcome of the code within 120 seconds: " +
		"the output of the installed Antigravity CLI is not what Duq expects"
	if err == nil || err.Error() != want || !errors.Is(err, errUnexpectedOutput) {
		t.Errorf("outcome returned %v, want %q", err, want)
	}
}

func TestARefusedAntigravityCodeEndsTheAttemptAsARefusal(t *testing.T) {
	err := refused(recorded(t, "login-refused.out"), errors.New("exit status 1"))
	var refusal engine.Refusal
	want := `the Antigravity CLI refused the code: token exchange failed: oauth2: "invalid_grant" "Malformed auth code."`
	if !errors.As(err, &refusal) || err.Error() != want {
		t.Fatalf("refused returned %v, want the refusal %q", err, want)
	}
}
