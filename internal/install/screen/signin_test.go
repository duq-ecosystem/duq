package screen

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// signInQuestion is the question of the sign-in tests.
const signInQuestion = "API key of the model provider"

func (d *display) signIn() install.SignIn {
	return styledSignIn{NewStyled(d.tty, d.tty, []string{"TERM=xterm-256color"})}
}

func TestEmptyCodeIsAskedAgainUnderTheField(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.signIn()
	asked := make(chan answer, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answer{code, err}
	}()
	d.waitFor(t, signInQuestion)
	d.typeKeys(t, "  "+enter)
	d.waitFor(t, "The answer is empty.")
	d.typeKeys(t, "code#state"+enter)
	got := <-asked
	if got.err != nil || got.text != "code#state" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "code#state")
	}
}

func TestCtrlCInTheFieldInterruptsAndEndsItsLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.signIn()
	asked := make(chan answer, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answer{code, err}
	}()
	d.waitFor(t, signInQuestion)
	d.typeKeys(t, "sk-")
	d.waitFor(t, "sk-")
	d.typeKeys(t, ctrlC)
	if got := <-asked; !errors.Is(got.err, install.ErrInterrupted) {
		t.Errorf("Ask returned %q and %v, want %v", got.text, got.err, install.ErrInterrupted)
	}
	if _, err := io.WriteString(d.tty, "next\n"); err != nil {
		t.Fatal(err)
	}
	d.waitFor(t, "next")
	if rowOf(d, "next") < 0 {
		t.Errorf("the answer is not a row of its own:\n%s", d.screen())
	}
}

func TestPlainCodeIsAskedAgainAfterAnEmptyLine(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	s := plainSignIn{NewPlain(strings.NewReader("\n  \ncode#state\n"), &out, nil)}
	code, err := s.Ask(t.Context(), signInQuestion)
	if err != nil || code != "code#state" {
		t.Errorf("Ask returned %q and %v, want %q", code, err, "code#state")
	}
	want := strings.Repeat(signInQuestion+": ", 3)
	if out.String() != want {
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
	asked := make(chan answer, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answer{code, err}
	}()
	screen := d.waitFor(t, signInQuestion)
	if strings.Index(screen, refusal) > strings.Index(screen, signInQuestion) {
		t.Errorf("the refusal is not above the question:\n%s", screen)
	}
	if rowOf(d, "✗ "+refusal) < 0 {
		t.Errorf("the refusal is not a row of its own:\n%s", d.screen())
	}
	d.typeKeys(t, "key"+enter)
	if got := <-asked; got.err != nil || got.text != "key" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "key")
	}
}

func TestThePlainRefusalIsALine(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := (plainSignIn{NewPlain(strings.NewReader(""), &out, nil)}).Refused(t.Context(), "the provider refused this key"); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "the provider refused this key\n"; got != want {
		t.Errorf("the plain refusal is %q, want %q", got, want)
	}
}

func TestTheCheckOfTheAnswerTurnsThenShowsSignedIn(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.signIn()
	release := make(chan struct{})
	checked := make(chan error, 1)
	go func() {
		checked <- s.Check(t.Context(), func(context.Context) error {
			<-release
			return nil
		})
	}()
	d.waitFor(t, "🦆", "Checking the answer")
	close(release)
	if err := <-checked; err != nil {
		t.Fatal(err)
	}
	d.waitFor(t, "✓ Signed in")
}

func TestAFailedCheckShowsACrossAndReturnsItsError(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.signIn()
	failed := errors.New("the provider refused this key")
	if err := s.Check(t.Context(), func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Errorf("Check returned %v, want %v", err, failed)
	}
	d.waitFor(t, "✗ Checking the answer")
}

func TestThePlainCheckPrintsSignedIn(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := (plainSignIn{NewPlain(strings.NewReader(""), &out, nil)}).Check(t.Context(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "Signed in\n"; got != want {
		t.Errorf("the plain check printed %q, want %q", got, want)
	}
}
