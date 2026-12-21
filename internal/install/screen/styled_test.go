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
	Link(ctx context.Context, prompt, link string) error
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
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
}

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
			return d.pairing().Wait(t.Context(), "Waiting for you in the chat", func(context.Context) (string, error) {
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

func TestWaitShowsTheLinkAndTheDuckThenTheReturnedLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in the chat", pairingLink); err != nil {
		t.Fatalf("Link(ctx, prompt, pairingLink) = %v; want nil", err)
	}
	release := make(chan struct{})
	waited := make(chan error, 1)
	go func() {
		waited <- s.Wait(t.Context(), "Waiting for you in the chat", func(context.Context) (string, error) {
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

func TestWaitInterruptedByCtrlCLeavesTheCursorOnALineOfItsOwn(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in the chat", pairingLink); err != nil {
		t.Fatalf("Link(ctx, prompt, pairingLink) = %v; want nil", err)
	}
	// The context of duq pair, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() {
		waited <- s.Wait(ctx, "Waiting for you in the chat", func(ctx context.Context) (string, error) {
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
