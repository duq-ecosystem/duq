package screen_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// signInQuestion is the question of the sign-in tests.
const signInQuestion = "Secret of the test"

// signIn is Duq's screen of a sign-in.
type signIn interface {
	Steps(steps []string) error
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
		t.Errorf("Ask(ctx, signInQuestion) = %q, %v; want %q, nil", got.text, got.err, "code#state")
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
		t.Errorf("Ask(ctx, signInQuestion) = %q, %v; want %v", got.text, got.err, install.ErrInterrupted)
	}
	if _, err := io.WriteString(d, "next\n"); err != nil {
		t.Fatalf("writing a line after the question: %v", err)
	}
	if d.rowOf("next") < 0 {
		t.Errorf("Ask interrupted left the cursor so that the next line shares a row; want a row of its own:\n%s", d.Text())
	}
}

func TestPlainCodeIsAskedAgainAfterAnEmptyLine(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code, err := plainSignIn("\n  \ncode#state\n", &out).Ask(t.Context(), signInQuestion)
	if err != nil || code != "code#state" {
		t.Errorf("Ask(ctx, signInQuestion) = %q, %v; want %q, nil", code, err, "code#state")
	}
	if want := strings.Repeat(signInQuestion+": ", 3); out.String() != want {
		t.Errorf("Ask wrote %q; want %q", out.String(), want)
	}
}

// Pipeline: The plain dialogue returns the answer without its spaces.
func TestThePlainDialogueReturnsTheAnswerWithoutItsSpaces(t *testing.T) {
	t.Parallel()
	const question = "API key of the model provider"
	var out strings.Builder
	key, err := plainSignIn("\n key \n", &out).Ask(t.Context(), question)
	if err != nil || key != "key" {
		t.Errorf("Ask(ctx, %q) = %q, %v; want %q, nil", question, key, err, "key")
	}
	if want := strings.Repeat(question+": ", 2); out.String() != want {
		t.Errorf("Ask wrote %q; want %q", out.String(), want)
	}
}

// Pipeline: The check returns the error of what it ran.
func TestThePlainCheckReturnsTheErrorOfWhatItRan(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	err := plainSignIn("", &out).Check(t.Context(), func(context.Context) error {
		return engineadapter.RefusalError{Err: errors.New("the provider refused this key")}
	})
	if refusal := (engineadapter.RefusalError{}); !errors.As(err, &refusal) {
		t.Errorf("Check(ctx, run) = %#v; want a RefusalError", err)
	}
	if strings.Contains(out.String(), "Signed in") {
		t.Errorf("Check printed %q; want no Signed in", out.String())
	}
}

func TestTheRefusalIsShownOnARowOfItsOwnAboveTheNextQuestion(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.signIn()
	const refusal = "the provider refused this key"
	if err := s.Refused(t.Context(), refusal); err != nil {
		t.Fatalf("Refused(ctx, refusal) = %v; want nil", err)
	}
	asked := make(chan answered, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answered{code, err}
	}()
	if text := d.WaitFor(t, signInQuestion); strings.Index(text, refusal) > strings.Index(text, signInQuestion) {
		t.Errorf("Refused, then Ask, drew the refusal under the question; want it above:\n%s", text)
	}
	if d.rowOf("✗ "+refusal) < 0 {
		t.Errorf("Refused drew the refusal on a shared row; want a row of its own:\n%s", d.Text())
	}
	d.typeKeys(t, "key"+enter)
	if got := <-asked; got.err != nil || got.text != "key" {
		t.Errorf("Ask(ctx, signInQuestion) = %q, %v; want %q, nil", got.text, got.err, "key")
	}
}

func TestThePlainRefusalAndCheckAreLines(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	s := plainSignIn("", &out)
	if err := s.Refused(t.Context(), "the provider refused this key"); err != nil {
		t.Fatalf("Refused(ctx, refusal) = %v; want nil", err)
	}
	if err := s.Check(t.Context(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("Check(ctx, run) = %v; want nil", err)
	}
	if got, want := out.String(), "the provider refused this key\nSigned in\n"; got != want {
		t.Errorf("Refused and Check printed %q; want %q", got, want)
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
		t.Fatalf("Check(ctx, run) = %v; want nil", err)
	}
	d.WaitFor(t, "✓ Signed in")
}

func TestAFailedCheckShowsACrossAndReturnsItsError(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	failed := errors.New("the provider refused this key")
	if err := d.signIn().Check(t.Context(), func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Errorf("Check(ctx, run) = %v; want %v", err, failed)
	}
	d.WaitFor(t, "✗ Checking the answer")
}

// Pipeline: The styled screen shows the steps of a sign-in numbered under their heading.
func TestTheStepsOfASignInAreNumberedRowsUnderTheirHeading(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	if err := d.signIn().Steps([]string{"Open the link.", "Copy the secret."}); err != nil {
		t.Fatalf("Steps(steps) = %v; want nil", err)
	}
	if _, err := io.WriteString(d, "next\n"); err != nil {
		t.Fatalf("writing a line after the steps: %v", err)
	}
	heading := d.rowOf("The steps of this sign-in:")
	rows := []int{d.rowOf("1. Open the link."), d.rowOf("2. Copy the secret."), d.rowOf("next")}
	if heading < 0 || !slices.Equal(rows, []int{heading + 1, heading + 2, heading + 4}) {
		t.Errorf("Steps drew the heading at the row %d and the rest at %v; want the two steps under it, an empty row and the next line:\n%s",
			heading, rows, d.Text())
	}
}

// Pipeline: The plain screen prints the steps of a sign-in as lines.
func TestThePlainStepsOfASignInAreLines(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if err := plainSignIn("", &out).Steps([]string{"Open the link.", "Copy the secret."}); err != nil {
		t.Fatalf("Steps(steps) = %v; want nil", err)
	}
	if got, want := out.String(), "The steps of this sign-in:\n1. Open the link.\n2. Copy the secret.\n\n"; got != want {
		t.Errorf("Steps printed %q; want %q", got, want)
	}
}

// Pipeline: A sign-in without steps shows nothing.
func TestASignInWithoutStepsShowsNothing(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	var out strings.Builder
	if err := errors.Join(d.signIn().Steps(nil), plainSignIn("", &out).Steps(nil)); err != nil {
		t.Fatalf("Steps(nil) = %v; want nil", err)
	}
	if d.Text() != "" || out.String() != "" {
		t.Errorf("Steps(nil) drew %q and printed %q; want nothing", d.Text(), out.String())
	}
}
