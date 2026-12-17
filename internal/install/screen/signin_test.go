package screen

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

// signInLink is the link of the sign-in tests: the form of the Claude CLI's link, with a made-up code.
const signInLink = "https://claude.ai/oauth/authorize?IAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// The prompt and the question of the sign-in tests.
const (
	signInPrompt   = "Open this link to sign in to Claude"
	signInQuestion = "Paste the code from the page"
)

func (d *display) signIn() SignIn {
	return StyledSignIn(d.tty, d.tty, []string{"TERM=xterm-256color"})
}

func TestSignInShowsTheLinkTheHintAndTheCodeField(t *testing.T) {
	d := newDisplay(t)
	s := d.signIn()
	if err := s.Link(t.Context(), signInPrompt, signInLink); err != nil {
		t.Fatal(err)
	}
	asked := make(chan answer, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answer{code, err}
	}()
	screen := d.waitFor(t, signInQuestion)
	t.Logf("the sign-in:\n%s", screen)
	if strings.Contains(d.settled(t), hyperlink) {
		t.Errorf("the output holds a terminal hyperlink")
	}
	prompt := rowOf(t, d, signInPrompt+":")
	if rowOf(t, d, signInLink) != prompt+1 || rowOf(t, d, hintOpen) != prompt+2 || rowOf(t, d, hintCopy) != prompt+3 {
		t.Errorf("the prompt, the link and the two hint lines are not rows of their own in order:\n%s", screen)
	}
	if strings.Index(screen, hintCopy) > strings.Index(screen, signInQuestion) {
		t.Errorf("the question is not under the hint:\n%s", screen)
	}
	d.typeKeys(t, "code#state"+enter)
	got := <-asked
	if got.err != nil || got.text != "code#state" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "code#state")
	}
}

func TestEmptyCodeIsAskedAgainUnderTheField(t *testing.T) {
	d := newDisplay(t)
	s := d.signIn()
	asked := make(chan answer, 1)
	go func() {
		code, err := s.Ask(t.Context(), signInQuestion)
		asked <- answer{code, err}
	}()
	d.waitFor(t, signInQuestion)
	d.typeKeys(t, "  "+enter)
	t.Logf("the empty answer:\n%s", d.waitFor(t, "The answer is empty."))
	d.typeKeys(t, "code#state"+enter)
	got := <-asked
	if got.err != nil || got.text != "code#state" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "code#state")
	}
}

func TestCtrlCInTheFieldInterruptsAndEndsItsLine(t *testing.T) {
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
	if got := <-asked; !errors.Is(got.err, ErrInterrupted) {
		t.Errorf("Ask returned %q and %v, want %v", got.text, got.err, ErrInterrupted)
	}
	if _, err := io.WriteString(d.tty, "next\n"); err != nil {
		t.Fatal(err)
	}
	d.waitFor(t, "next")
	rowOf(t, d, "next")
}

func TestPlainCodeIsAskedAgainAfterAnEmptyLine(t *testing.T) {
	var out bytes.Buffer
	s := PlainSignIn(strings.NewReader("\n  \ncode#state\n"), &out)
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
	rowOf(t, d, "✗ "+refusal)
	d.typeKeys(t, "key"+enter)
	if got := <-asked; got.err != nil || got.text != "key" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "key")
	}
}

func TestThePlainRefusalIsALine(t *testing.T) {
	var out bytes.Buffer
	if err := PlainSignIn(strings.NewReader(""), &out).Refused(t.Context(), "the provider refused this key"); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "the provider refused this key\n"; got != want {
		t.Errorf("the plain refusal is %q, want %q", got, want)
	}
}

func TestTheCheckOfTheAnswerTurnsThenShowsSignedIn(t *testing.T) {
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
	t.Logf("the running check:\n%s", d.waitFor(t, "🦆", "Checking the answer"))
	close(release)
	if err := <-checked; err != nil {
		t.Fatal(err)
	}
	t.Logf("the finished check:\n%s", d.waitFor(t, "✓ Signed in"))
}

func TestAFailedCheckShowsACrossAndReturnsItsError(t *testing.T) {
	d := newDisplay(t)
	s := d.signIn()
	failed := errors.New("the provider refused this key")
	if err := s.Check(t.Context(), func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Errorf("Check returned %v, want %v", err, failed)
	}
	t.Logf("the failed check:\n%s", d.waitFor(t, "✗ Checking the answer"))
}

func TestThePlainCheckPrintsSignedIn(t *testing.T) {
	var out bytes.Buffer
	if err := PlainSignIn(strings.NewReader(""), &out).Check(t.Context(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "Signed in\n"; got != want {
		t.Errorf("the plain check printed %q, want %q", got, want)
	}
}
