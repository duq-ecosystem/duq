package screen_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// signInQuestion is the question of the sign-in tests.
const signInQuestion = "Secret of the test"

// signIn is Duq's screen of a sign-in.
type signIn interface {
	Ask(ctx context.Context, question string) (string, error)
	Refused(ctx context.Context, text string) error
	Check(ctx context.Context, run func(ctx context.Context) error) error
}

// signIn returns the styled screen of a sign-in on the display.
func (d *display) signIn() signIn {
	return screen.ForSignIn(d.terminal, d.keys, d, []string{"TERM=xterm-256color"})
}

// plainSignIn returns the plain screen of a sign-in that reads answers and prints into out.
func plainSignIn(answers string, out io.Writer) signIn {
	return screen.ForSignIn(screen.Display{}, strings.NewReader(answers), out, nil)
}

func TestEmptyCodeIsAskedAgainUnderTheField(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	asked := make(chan answered, 1)
	go func() {
		code, err := d.signIn().Ask(t.Context(), signInQuestion)
		asked <- answered{code, err}
	}()
	d.WaitFor(t, signInQuestion)
	d.typeKeys(t, "  "+enter)
	d.WaitFor(t, "The answer is empty.")
	d.typeKeys(t, "code#state"+enter)
	if got := <-asked; got.err != nil || got.text != "code#state" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "code#state")
	}
}

func TestCtrlCInTheFieldInterruptsAndEndsItsLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	asked := make(chan answered, 1)
	go func() {
		code, err := d.signIn().Ask(t.Context(), signInQuestion)
		asked <- answered{code, err}
	}()
	d.WaitFor(t, signInQuestion)
	d.typeKeys(t, "sk-")
	d.WaitFor(t, "sk-")
	d.typeKeys(t, ctrlC)
	if got := <-asked; !errors.Is(got.err, install.ErrInterrupted) {
		t.Errorf("Ask returned %q and %v, want %v", got.text, got.err, install.ErrInterrupted)
	}
	if _, err := io.WriteString(d, "next\n"); err != nil {
		t.Fatal(err)
	}
	if d.rowOf("next") < 0 {
		t.Errorf("the answer is not a row of its own:\n%s", d.Text())
	}
}

func TestPlainCodeIsAskedAgainAfterAnEmptyLine(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code, err := plainSignIn("\n  \ncode#state\n", &out).Ask(t.Context(), signInQuestion)
	if err != nil || code != "code#state" {
		t.Errorf("Ask returned %q and %v, want %q", code, err, "code#state")
	}
	if want := strings.Repeat(signInQuestion+": ", 3); out.String() != want {
		t.Errorf("the plain screen wrote %q, want %q", out.String(), want)
	}
}

func TestTheRefusalIsShownOnARowOfItsOwnAboveTheNextQuestion(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.signIn()
	const refusal = "the provider refused this key"
	if err := s.Refused(t.Context(), refusal); err != nil {
		t.Fatal(err)
	}
	asked := make(chan answered, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answered{code, err}
	}()
	if text := d.WaitFor(t, signInQuestion); strings.Index(text, refusal) > strings.Index(text, signInQuestion) {
		t.Errorf("the refusal is not above the question:\n%s", text)
	}
	if d.rowOf("✗ "+refusal) < 0 {
		t.Errorf("the refusal is not a row of its own:\n%s", d.Text())
	}
	d.typeKeys(t, "key"+enter)
	if got := <-asked; got.err != nil || got.text != "key" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "key")
	}
}

func TestThePlainRefusalAndCheckAreLines(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	s := plainSignIn("", &out)
	if err := s.Refused(t.Context(), "the provider refused this key"); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(t.Context(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "the provider refused this key\nSigned in\n"; got != want {
		t.Errorf("the plain refusal and check printed %q, want %q", got, want)
	}
}

func TestTheCheckOfTheAnswerTurnsThenShowsSignedIn(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	release := make(chan struct{})
	checked := make(chan error, 1)
	go func() {
		checked <- d.signIn().Check(t.Context(), func(context.Context) error {
			<-release
			return nil
		})
	}()
	d.WaitFor(t, "🦆", "Checking the answer")
	close(release)
	if err := <-checked; err != nil {
		t.Fatal(err)
	}
	d.WaitFor(t, "✓ Signed in")
}

func TestAFailedCheckShowsACrossAndReturnsItsError(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	failed := errors.New("the provider refused this key")
	if err := d.signIn().Check(t.Context(), func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Errorf("Check returned %v, want %v", err, failed)
	}
	d.WaitFor(t, "✗ Checking the answer")
}
