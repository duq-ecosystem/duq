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
			t.Error(err)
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
		t.Fatal(err)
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
		t.Errorf("Choose returned %q and %v, want %q", got.text, got.err, "two")
	}
}

func TestRefusedAnswerIsShownUnderTheField(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	if err := s.Header(); err != nil {
		t.Fatal(err)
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
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "good")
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
		t.Errorf("Ask returned %q and %v, want %v", got.text, got.err, failed)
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
		t.Errorf("Step returned %v, want %v", err, failed)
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
		t.Fatal(err)
	}
	if err := s.Done("Duq is installed.", "It has written to you in the chat."); err != nil {
		t.Fatal(err)
	}
	text := d.WaitFor(t, "✓ Database", "✓ Duq is installed.", "It has written to you in the chat.")
	if strings.Contains(text, "noise") || strings.Contains(text, "🦆") {
		t.Errorf("the screen shows the output or the duck of a finished step:\n%s", text)
	}
	if err := s.Done("Duq is installed.", ""); err != nil {
		t.Fatal(err)
	}
	if raw := d.Raw(); !strings.HasSuffix(raw, "Duq is installed.\n") {
		t.Errorf("the closing without a note drew %q, want nothing after its title's line", raw)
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
		t.Fatal(err)
	}
	if strings.Contains(text, "🦆") || !strings.ContainsAny(text, "⣾⣽⣻⢿⡿⣟⣯⣷") {
		t.Errorf("the running step without colours is not a braille spinner:\n%s", text)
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
		t.Errorf("Choose returned %q and %v, want %v", got.text, got.err, install.ErrInterrupted)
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
		t.Errorf("Step returned %v, want %v", err, context.Canceled)
	}
	if !stopped {
		t.Error("Step returned before its command stopped")
	}
}

// queries are the terminal queries of the styled dialogue's library: synchronized output, Unicode core, the keyboard
// enhancements and Primary Device Attributes.
var queries = []string{"\x1b[?2026$p", "\x1b[?2027$p", "\x1b[?u", "\x1b[c"}

func TestALineWithTheDuckIsAProgramWithoutInput(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T, d *display) error{
		"step": func(t *testing.T, d *display) error {
			t.Helper()
			return d.styled().Step(t.Context(), "Database", func(context.Context, io.Writer, io.Writer) error {
				typed := make(chan error, 1)
				go func() {
					_, err := io.WriteString(d.keyboard, "typed"+enter)
					typed <- err
				}()
				t.Cleanup(func() {
					if err := <-typed; err != nil {
						t.Error(err)
					}
				})
				return nil
			})
		},
		"wait": func(t *testing.T, d *display) error {
			t.Helper()
			return d.pairing().Wait(t.Context(), "Waiting for you in the chat", func(context.Context) (string, error) {
				return "Owner: Ann", nil
			})
		},
		"check": func(t *testing.T, d *display) error {
			t.Helper()
			return d.signIn().Check(t.Context(), func(context.Context) error { return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := newDisplay(t)
			if err := run(t, d); err != nil {
				t.Fatal(err)
			}
			for _, query := range queries {
				if strings.Contains(d.Raw(), query) {
					t.Errorf("the %s sent the terminal the query %q:\n%q", name, query, d.Raw())
				}
			}
			if name != "step" {
				return
			}
			if answer, err := d.styled().Ask(t.Context(), tokenQuestion, refusing); err != nil || answer != "typed" {
				t.Errorf("the question after the step got %q and %v, want the keys typed during the step", answer, err)
			}
		})
	}
}

func TestWaitShowsTheLinkAndTheDuckThenTheReturnedLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in the chat", pairingLink); err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	if text := d.WaitFor(t, "✓ Owner: Ann"); strings.Contains(text, "Waiting for you in the chat") {
		t.Errorf("the screen still shows what was waited for:\n%s", text)
	}
}

func TestWaitInterruptedByCtrlCLeavesTheCursorOnALineOfItsOwn(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in the chat", pairingLink); err != nil {
		t.Fatal(err)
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
		t.Fatalf("Wait returned %v, want %v", err, context.Canceled)
	}
	if _, err := io.WriteString(d, "duq: interrupted\n"); err != nil {
		t.Fatal(err)
	}
	if d.rowOf("duq: interrupted") < 0 {
		t.Errorf("the line printed after the interrupted wait shares a row:\n%s", d.Text())
	}
}
