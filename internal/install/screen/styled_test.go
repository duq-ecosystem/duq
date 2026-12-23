package screen_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/install/screen/screentest"
)

// display is a terminal in the test's process: the screen a styled screen draws on, and the keyboard that types into
// it.
type display struct {
	*screentest.Screen
	terminal screen.Display
	keys     *io.PipeReader
	keyboard *io.PipeWriter
}

// newDisplay returns a colour terminal of 30 rows and 100 columns.
func newDisplay(t *testing.T) *display {
	t.Helper()
	return newDisplayOf(t, 30, 100, colorprofile.ANSI256)
}

// newDisplayOf returns a terminal of rows and cols with the colour profile.
func newDisplayOf(t *testing.T, rows, cols int, profile colorprofile.Profile) *display {
	t.Helper()
	keys, keyboard := io.Pipe()
	t.Cleanup(func() {
		if err := keyboard.Close(); err != nil {
			t.Errorf("closing the keyboard: %v", err)
		}
	})
	return &display{Screen: screentest.New(rows, cols), keys: keys, keyboard: keyboard,
		terminal: screen.Display{Terminal: true, Cols: cols, Rows: rows, Profile: profile}}
}

// styled returns the installer's styled screen on the display.
func (d *display) styled() install.Screen {
	return screen.For(d.terminal, d.keys, d, nil, []string{"TERM=xterm-256color"})
}

// pairing returns the styled screen of the pairing on the display.
func (d *display) pairing() interface {
	Pair(ctx context.Context, prompt, link, title string, run func(ctx context.Context) (string, error)) error
} {
	return screen.ForPairing(d.terminal, d.keys, d, []string{"TERM=xterm-256color"})
}

// typeKeys types keys on the display.
func (d *display) typeKeys(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(d.keyboard, keys); err != nil {
		t.Fatalf("typing %q: %v", keys, err)
	}
}

// rowOf returns the index of the row of the screen that is text, or -1.
func (d *display) rowOf(text string) int {
	return slices.IndexFunc(d.Rows(), func(row string) bool { return strings.TrimRight(row, " ") == text })
}

// rowWith returns the index of the first row of the screen that holds text, or -1.
func (d *display) rowWith(text string) int {
	return slices.IndexFunc(d.Rows(), func(row string) bool { return strings.Contains(row, text) })
}

// answered is what a question returned.
type answered struct {
	text string
	err  error
}

// The keys of a terminal.
const (
	arrowDown = "\x1b[B"
	enter     = "\r"
	ctrlC     = "\x03"
	backspace = "\x7f"
)

// Pipeline: Arrow-down and Enter choose the second engine.
// Pipeline: An answered menu leaves a check mark with the option.
func TestArrowDownAndEnterChooseTheSecondEngine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	chosen := make(chan answered, 1)
	go func() {
		name, err := s.Choose(t.Context(), "Engine", engines)
		chosen <- answered{name, err}
	}()
	d.WaitFor(t, "Engine", "one — the first engine", "two — the second engine", "three — the third engine")
	d.typeKeys(t, arrowDown)
	d.WaitFor(t, "> two")
	d.typeKeys(t, enter)
	if got := <-chosen; got.err != nil || got.text != "two" {
		t.Errorf("Choose(ctx, Engine, engines) = %q, %v; want %q, nil", got.text, got.err, "two")
	}
	if text := d.WaitFor(t, "✓ Engine: two"); strings.Contains(text, "the second engine") {
		t.Errorf("an answered menu left its options on the screen; want the check mark alone:\n%s", text)
	}
}

// Pipeline: A refused token is shown under the field.
func TestRefusedAnswerIsShownUnderTheField(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	if err := s.Header(); err != nil {
		t.Fatalf("Header() = %v; want nil", err)
	}
	asked := make(chan answered, 1)
	go func() {
		token, err := s.Ask(t.Context(), tokenQuestion, refusing)
		asked <- answered{token, err}
	}()
	d.WaitFor(t, "Duq", "Personal AI assistant. Setting up this server.", "The chat bot token", "Create a bot and paste its token.")
	d.typeKeys(t, "bad"+enter)
	d.WaitFor(t, "The chat refused this token.")
	d.typeKeys(t, strings.Repeat(backspace, 3)+"good"+enter)
	if got := <-asked; got.err != nil || got.text != "good" {
		t.Errorf("Ask(ctx, tokenQuestion, refusing) = %q, %v; want %q, nil", got.text, got.err, "good")
	}
}

// Pipeline: The check of an answer is shown under the field while it runs.
func TestTheCheckOfAnAnswerIsShownUnderTheFieldWhileItRuns(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	release := make(chan struct{})
	var checked []string
	asked := make(chan answered, 1)
	go func() {
		token, err := d.styled().Ask(t.Context(), tokenQuestion, func(_ context.Context, answer string) (string, error) {
			checked = append(checked, answer)
			<-release
			return "", nil
		})
		asked <- answered{token, err}
	}()
	d.WaitFor(t, "The chat bot token")
	d.typeKeys(t, " good "+enter)
	d.WaitFor(t, "🦆", "Checking the answer")
	if field, check := d.rowWith("The chat bot token"), d.rowWith("Checking the answer"); field < 0 || check <= field {
		t.Errorf("the check is drawn at the row %d and the field at %d; want the check under the field, which stays:\n%s", check, field, d.Text())
	}
	d.typeKeys(t, "typed while it is checked"+enter)
	close(release)
	if got := <-asked; got.err != nil || got.text != "good" {
		t.Errorf("Ask(ctx, tokenQuestion, check) = %q, %v; want %q, nil", got.text, got.err, "good")
	}
	if !slices.Equal(checked, []string{"good"}) {
		t.Errorf("Ask asked its check of %q; want of the answer once, without the spaces around it", checked)
	}
	if text := d.Text(); strings.Contains(text, "Checking the answer") || strings.Contains(text, "The chat bot token") {
		t.Errorf("an accepted answer left the field or its check on the screen; want neither:\n%s", text)
	}
}

// Pipeline: Ctrl-C while an answer is checked stops the check.
func TestCtrlCWhileAnAnswerIsCheckedStopsTheCheck(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	var stopped bool
	asked := make(chan answered, 1)
	go func() {
		token, err := d.styled().Ask(t.Context(), tokenQuestion, func(ctx context.Context, _ string) (string, error) {
			<-ctx.Done()
			stopped = true
			return "", ctx.Err()
		})
		asked <- answered{token, err}
	}()
	d.WaitFor(t, "The chat bot token")
	d.typeKeys(t, "token"+enter)
	d.WaitFor(t, "Checking the answer")
	d.typeKeys(t, ctrlC)
	if got := <-asked; !errors.Is(got.err, install.ErrInterrupted) || !stopped {
		t.Errorf("Ask(ctx, tokenQuestion, check) = %q, %v with the check stopped: %t; want %v after the check stopped",
			got.text, got.err, stopped, install.ErrInterrupted)
	}
}

// Pipeline: A question whose check fails ends with its check's error.
func TestAStyledQuestionEndsWithTheErrorOfTheCheck(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	failed := errors.New("channel unreachable")
	asked := make(chan answered, 1)
	go func() {
		token, err := d.styled().Ask(t.Context(), tokenQuestion, func(context.Context, string) (string, error) { return "", failed })
		asked <- answered{token, err}
	}()
	d.WaitFor(t, "The chat bot token")
	d.typeKeys(t, "token"+enter)
	if got := <-asked; !errors.Is(got.err, failed) {
		t.Errorf("Ask(ctx, tokenQuestion, check) = %q, %v; want %v", got.text, got.err, failed)
	}
}

// Pipeline: A failing step shows its output.
func TestFailingStepShowsItsOutput(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	failed := errors.New("exit status 1")
	err := d.styled().Step(t.Context(), "Starting Duq", func(_ context.Context, stdout, _ io.Writer) error {
		if _, err := fmt.Fprint(stdout, "boom\n"); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Errorf("Step(ctx, Starting Duq, command) = %v; want %v", err, failed)
	}
	d.WaitFor(t, "✗ Starting Duq\nboom")
}

// Pipeline: A step shows the duck while it runs and a check mark after.
func TestStepShowsTheDuckWhileItRunsAndACheckMarkAfter(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	release := make(chan struct{})
	stepped := make(chan error, 1)
	go func() {
		stepped <- s.Step(t.Context(), "Database", func(_ context.Context, stdout, _ io.Writer) error {
			if _, err := fmt.Fprint(stdout, "noise\n"); err != nil {
				return err
			}
			<-release
			return nil
		})
	}()
	d.WaitFor(t, "🦆", "Database")
	close(release)
	if err := <-stepped; err != nil {
		t.Fatalf("Step(ctx, Database, command) = %v; want nil", err)
	}
	if err := s.Done("Duq is installed.", "It has written to you in the chat."); err != nil {
		t.Fatalf("Done(title, note) = %v; want nil", err)
	}
	text := d.WaitFor(t, "✓ Database", "✓ Duq is installed.", "It has written to you in the chat.")
	if strings.Contains(text, "noise") || strings.Contains(text, "🦆") {
		t.Errorf("Step and Done left the output or the duck of a finished step; want neither:\n%s", text)
	}
	if err := s.Done("Duq is installed.", ""); err != nil {
		t.Fatalf("Done(title, \"\") = %v; want nil", err)
	}
	if raw := d.Raw(); !strings.HasSuffix(raw, "Duq is installed.\n") {
		t.Errorf("Done(title, \"\") drew %q; want nothing after its title's line", raw)
	}
}

// Pipeline: A step without colours shows a braille spinner.
func TestStepWithoutColoursShowsABrailleSpinner(t *testing.T) {
	t.Parallel()
	d := newDisplayOf(t, 30, 100, colorprofile.Ascii)
	release := make(chan struct{})
	stepped := make(chan error, 1)
	go func() {
		stepped <- d.styled().Step(t.Context(), "Node", func(context.Context, io.Writer, io.Writer) error {
			<-release
			return nil
		})
	}()
	text := d.WaitFor(t, "Node")
	close(release)
	if err := <-stepped; err != nil {
		t.Fatalf("Step(ctx, Node, command) = %v; want nil", err)
	}
	if strings.Contains(text, "🦆") || !strings.ContainsAny(text, "⣾⣽⣻⢿⡿⣟⣯⣷") {
		t.Errorf("Step without colours drew no braille spinner or the duck; want a braille spinner:\n%s", text)
	}
}

// Pipeline: The engine menu interrupted by Ctrl-C has left the terminal.
func TestCtrlCInAQuestionInterrupts(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	chosen := make(chan answered, 1)
	go func() {
		name, err := d.styled().Choose(t.Context(), "Engine", engines)
		chosen <- answered{name, err}
	}()
	d.WaitFor(t, "three")
	d.typeKeys(t, ctrlC)
	if got := <-chosen; !errors.Is(got.err, install.ErrInterrupted) {
		t.Errorf("Choose(ctx, Engine, engines) = %q, %v; want %v", got.text, got.err, install.ErrInterrupted)
	}
}

// Pipeline: An interrupted step returns only after its command stopped.
func TestInterruptOfAStepStopsItsCommandAndReturnsTheInterrupt(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	// The installer's context, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	var stopped bool
	stepped := make(chan error, 1)
	go func() {
		stepped <- d.styled().Step(ctx, "Starting Duq", func(ctx context.Context, _, _ io.Writer) error {
			<-ctx.Done()
			stopped = true
			return ctx.Err()
		})
	}()
	d.WaitFor(t, "Starting Duq")
	interrupt()
	if err := <-stepped; !errors.Is(err, context.Canceled) {
		t.Errorf("Step(interrupted ctx, Starting Duq, command) = %v; want %v", err, context.Canceled)
	}
	if !stopped {
		t.Error("Step returned before its command stopped; want after")
	}
}

// queries are the terminal queries of the styled dialogue's library: synchronized output, Unicode core, the keyboard
// enhancements and Primary Device Attributes.
var queries = []string{"\x1b[?2026$p", "\x1b[?2027$p", "\x1b[?u", "\x1b[c"}

// Pipeline: A line with the duck sends the terminal no query.
// Pipeline: The line with the duck is a program without input.
func TestALineWithTheDuckIsAProgramWithoutInput(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		run  func(t *testing.T, d *display) error
		// typed is whether run types keys, which the question after it gets.
		typed bool
	}{
		{name: "step", typed: true, run: func(t *testing.T, d *display) error {
			t.Helper()
			return d.styled().Step(t.Context(), "Database", func(context.Context, io.Writer, io.Writer) error {
				typed := make(chan error, 1)
				go func() {
					_, err := io.WriteString(d.keyboard, "typed"+enter)
					typed <- err
				}()
				t.Cleanup(func() {
					if err := <-typed; err != nil {
						t.Errorf("typing during the step: %v", err)
					}
				})
				return nil
			})
		}},
		{name: "wait", run: func(t *testing.T, d *display) error {
			t.Helper()
			return d.pairing().Pair(t.Context(), "Open this link in the chat", pairingLink, "Waiting for you in the chat", func(context.Context) (string, error) {
				return "Owner: Ann", nil
			})
		}},
		{name: "check", run: func(t *testing.T, d *display) error {
			t.Helper()
			return d.signIn().Check(t.Context(), func(context.Context) error { return nil })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := newDisplay(t)
			if err := c.run(t, d); err != nil {
				t.Fatalf("the %s = %v; want nil", c.name, err)
			}
			for _, query := range queries {
				if strings.Contains(d.Raw(), query) {
					t.Errorf("the %s sent the terminal the query %q; want none:\n%q", c.name, query, d.Raw())
				}
			}
			if !c.typed {
				return
			}
			if answer, err := d.styled().Ask(t.Context(), tokenQuestion, refusing); err != nil || answer != "typed" {
				t.Errorf("Ask(ctx, tokenQuestion, refusing) after the %s = %q, %v; want the keys typed during it, nil", c.name, answer, err)
			}
		})
	}
}

// Pipeline: The pairing on a terminal shows the link, the duck and the owner.
func TestWaitShowsTheLinkAndTheDuckThenTheReturnedLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	release := make(chan struct{})
	waited := make(chan error, 1)
	go func() {
		waited <- s.Pair(t.Context(), "Open this link in the chat", pairingLink, "Waiting for you in the chat", func(context.Context) (string, error) {
			<-release
			return "Owner: Ann", nil
		})
	}()
	d.WaitFor(t, "Open this link in the chat:", pairingLink, hint, "🦆", "Waiting for you in the chat")
	close(release)
	if err := <-waited; err != nil {
		t.Fatalf("Wait(ctx, title, run) = %v; want nil", err)
	}
	if text := d.WaitFor(t, "✓ Owner: Ann"); strings.Contains(text, "Waiting for you in the chat") {
		t.Errorf("Wait left what was waited for on the screen; want it replaced by the returned line:\n%s", text)
	}
}

// Pipeline: The line after Ctrl-C in the styled wait is a line of its own.
func TestWaitInterruptedByCtrlCLeavesTheCursorOnALineOfItsOwn(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	// The context of duq pair, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() {
		waited <- s.Pair(ctx, "Open this link in the chat", pairingLink, "Waiting for you in the chat", func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		})
	}()
	d.WaitFor(t, "Waiting for you in the chat")
	interrupt()
	if err := <-waited; !errors.Is(err, context.Canceled) {
		t.Errorf("Wait(interrupted ctx, title, run) = %v; want %v", err, context.Canceled)
	}
	if _, err := io.WriteString(d, "duq: interrupted\n"); err != nil {
		t.Fatalf("writing a line after the wait: %v", err)
	}
	if d.rowOf("duq: interrupted") < 0 {
		t.Errorf("Wait interrupted left the cursor so that the next line shares a row; want a row of its own:\n%s", d.Text())
	}
}
