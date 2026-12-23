package screen_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// signInQuestion is the question of the sign-in tests.
const signInQuestion = "Secret of the test"

// signIn is Duq's screen of a sign-in.
type signIn interface {
	Steps(steps []string) error
	Ask(ctx context.Context, question string, check func(ctx context.Context, answer string) (string, error)) error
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

// keyRefusal is the refusal of the sign-in tests.
const keyRefusal = "the provider refused this key"

// provider is the check of a sign-in's answer that accepts the answer accepted alone and records what it is asked.
type provider struct {
	accepted string
	asked    []string
}

func (p *provider) check(_ context.Context, answer string) (string, error) {
	p.asked = append(p.asked, answer)
	if answer != p.accepted {
		return keyRefusal, nil
	}
	return "", nil
}

// Pipeline: An empty answer is asked again
func TestAnEmptyAnswerIsRefusedUnderTheFieldBeforeItsCheck(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	p := &provider{accepted: "code#state"}
	asked := make(chan error, 1)
	go func() { asked <- d.signIn().Ask(t.Context(), signInQuestion, p.check) }()
	d.WaitFor(t, signInQuestion)
	d.typeKeys(t, "  "+enter)
	d.WaitFor(t, "The answer is empty.")
	d.typeKeys(t, "code#state"+enter)
	if err := <-asked; err != nil || !slices.Equal(p.asked, []string{"code#state"}) {
		t.Errorf("Ask(ctx, signInQuestion, check) = %v, and asked its check of %q; want nil and the one answer that is not empty", err, p.asked)
	}
}

// Pipeline: A refused sign-in is shown and tried again
func TestARefusedSignInIsShownUnderTheFieldWhichStays(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	p := &provider{accepted: "sk-good"}
	asked := make(chan error, 1)
	go func() { asked <- d.signIn().Ask(t.Context(), signInQuestion, p.check) }()
	d.WaitFor(t, signInQuestion)
	d.typeKeys(t, "sk-bad"+enter)
	text := d.WaitFor(t, keyRefusal)
	if field, answer, refusal := d.rowWith(signInQuestion), d.rowWith("sk-bad"), d.rowWith(keyRefusal); field < 0 || answer <= field || refusal <= answer {
		t.Errorf("the question is drawn at the row %d, the refused answer at %d and the refusal at %d; want the refusal under the field, which stays with its answer:\n%s",
			field, answer, refusal, text)
	}
	if strings.Count(text, signInQuestion) != 1 || strings.Contains(text, "✗") {
		t.Errorf("a refused answer drew a second field or a cross; want the one field and the refusal under it:\n%s", text)
	}
	d.typeKeys(t, strings.Repeat(backspace, 3)+"good"+enter)
	if err := <-asked; err != nil || !slices.Equal(p.asked, []string{"sk-bad", "sk-good"}) {
		t.Errorf("Ask(ctx, signInQuestion, check) = %v, and asked its check of %q; want nil and each answer once", err, p.asked)
	}
	if text := d.WaitFor(t, "✓ Signed in"); strings.Contains(text, signInQuestion) || strings.Contains(text, keyRefusal) {
		t.Errorf("an accepted answer left the field or the refusal on the screen; want the check mark alone:\n%s", text)
	}
}

// Pipeline: Ctrl-C at the key question ends its line.
func TestCtrlCInTheFieldInterruptsAndEndsItsLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	p := &provider{}
	asked := make(chan error, 1)
	go func() { asked <- d.signIn().Ask(t.Context(), signInQuestion, p.check) }()
	d.WaitFor(t, signInQuestion)
	d.typeKeys(t, "sk-")
	d.WaitFor(t, "sk-")
	d.typeKeys(t, ctrlC)
	if err := <-asked; !errors.Is(err, install.ErrInterrupted) || len(p.asked) != 0 {
		t.Errorf("Ask(ctx, signInQuestion, check) = %v, and asked its check of %q; want %v and no check", err, p.asked, install.ErrInterrupted)
	}
	if _, err := io.WriteString(d, "next\n"); err != nil {
		t.Fatalf("writing a line after the question: %v", err)
	}
	if d.rowOf("next") < 0 {
		t.Errorf("Ask interrupted left the cursor so that the next line shares a row; want a row of its own:\n%s", d.Text())
	}
}

// Pipeline: The plain sign-in prints a refusal as a line and asks again
// Pipeline: The plain dialogue gives its check the answer without its spaces.
func TestThePlainSignInPrintsARefusalAsALineAndAsksAgain(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	p := &provider{accepted: "key"}
	if err := plainSignIn("\n  \nbad\n key \n", &out).Ask(t.Context(), signInQuestion, p.check); err != nil {
		t.Fatalf("Ask(ctx, signInQuestion, check) = %v; want nil", err)
	}
	if !slices.Equal(p.asked, []string{"bad", "key"}) {
		t.Errorf("Ask asked its check of %q; want of each answer that is not empty, without the spaces around it", p.asked)
	}
	const prompt = signInQuestion + ": "
	if want := strings.Repeat(prompt+"The answer is empty.\n", 2) + prompt + keyRefusal + "\n" + prompt; out.String() != want {
		t.Errorf("Ask wrote %q; want %q", out.String(), want)
	}
}

// Pipeline: The check returns the error of what it ran.
func TestThePlainCheckReturnsTheErrorOfWhatItRan(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	failed := errors.New("the runtime is signed out")
	if err := plainSignIn("", &out).Check(t.Context(), func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Errorf("Check(ctx, run) = %v; want %v", err, failed)
	}
	if out.String() != "" {
		t.Errorf("Check printed %q; want nothing", out.String())
	}
}

// Pipeline: The plain screen prints the outcome.
func TestThePlainCheckPrintsSignedIn(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if err := plainSignIn("", &out).Check(t.Context(), func(context.Context) error { return nil }); err != nil {
		t.Fatalf("Check(ctx, run) = %v; want nil", err)
	}
	if got, want := out.String(), "Signed in\n"; got != want {
		t.Errorf("Check printed %q; want %q", got, want)
	}
}

// Pipeline: The styled screen shows the check and its outcome.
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
