package screen

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/vito/midterm"
)

// display is a pseudo-terminal whose screen is read with a terminal emulator: a styled screen draws by moving the
// cursor, so what it shows is read off the emulator, not out of its output.
type display struct {
	// keyboard is the controlling side of the pseudo-terminal: what is written to it is typed.
	keyboard *os.File
	// tty is the side the styled screen runs on.
	tty *os.File

	mu      sync.Mutex
	changed *sync.Cond
	vt      *midterm.Terminal
	// raw is every byte drawn on the display.
	raw    strings.Builder
	closed bool
}

// newDisplay opens a pseudo-terminal of 30 rows and 100 columns and starts reading what is drawn on it.
func newDisplay(t *testing.T) *display {
	t.Helper()
	return newDisplayOf(t, 30, 100)
}

// newDisplayOf opens a pseudo-terminal of rows and cols and starts reading what is drawn on it.
func newDisplayOf(t *testing.T, rows, cols uint16) *display {
	t.Helper()
	keyboard, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(tty, &pty.Winsize{Rows: rows, Cols: cols}); err != nil {
		t.Fatal(err)
	}
	d := &display{keyboard: keyboard, tty: tty, vt: midterm.NewTerminal(int(rows), int(cols))}
	d.changed = sync.NewCond(&d.mu)
	read := make(chan struct{})
	go func() {
		defer close(read)
		buf := make([]byte, 4096)
		for {
			n, err := keyboard.Read(buf)
			d.mu.Lock()
			d.raw.Write(buf[:n])
			if _, werr := d.vt.Write(buf[:n]); werr != nil {
				t.Error(werr)
			}
			d.closed = err != nil
			d.changed.Broadcast()
			d.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		// Closing the terminal's side ends the read of the controlling side with EIO.
		if err := tty.Close(); err != nil {
			t.Error(err)
		}
		<-read
		if err := keyboard.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

// screen returns the rows of the screen, without the spaces at their ends.
func (d *display) screen() string {
	rows := make([]string, 0, len(d.vt.Content))
	for _, row := range d.vt.Content {
		rows = append(rows, strings.TrimRight(string(row), " "))
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n")
}

// waitFor waits until the screen holds every one of texts and returns it.
func (d *display) waitFor(t *testing.T, texts ...string) string {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	for {
		screen := d.screen()
		missing := false
		for _, text := range texts {
			missing = missing || !strings.Contains(screen, text)
		}
		if !missing {
			return screen
		}
		if d.closed {
			t.Fatalf("the screen holds no %q:\n%s", texts, screen)
		}
		d.changed.Wait()
	}
}

// settled marks the end of what was drawn so far with a title sequence of the terminal, which leaves the screen as
// it is, waits until the display has read up to it, and returns every byte drawn before it.
func (d *display) settled(t *testing.T) string {
	t.Helper()
	const title = "settled"
	marker := "\x1b]0;" + title + "\x07"
	if _, err := io.WriteString(d.tty, marker); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.vt.Title != title {
		if d.closed {
			t.Fatalf("the display closed before it read the marker:\n%s", d.screen())
		}
		d.changed.Wait()
	}
	return strings.TrimSuffix(d.raw.String(), marker)
}

// typeKeys types keys on the display.
func (d *display) typeKeys(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(d.keyboard, keys); err != nil {
		t.Fatal(err)
	}
}

// styled returns the styled screen on the display, in a colour terminal.
func (d *display) styled() Screen {
	return Styled(d.tty, d.tty, []string{"TERM=xterm-256color"})
}

func (d *display) pairing() Pairing {
	return StyledPairing(d.tty, d.tty, []string{"TERM=xterm-256color"})
}

// The keys of a terminal.
const (
	arrowDown = "\x1b[B"
	enter     = "\r"
	ctrlC     = "\x03"
	backspace = "\x7f"
)

type answer struct {
	text string
	err  error
}

func TestArrowDownAndEnterChooseTheSecondEngine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	chosen := make(chan answer, 1)
	go func() {
		name, err := s.Choose(t.Context(), "Engine", engines)
		chosen <- answer{name, err}
	}()
	screen := d.waitFor(t, "Engine", "antigravity — Google Antigravity CLI, your Google account",
		"claude — Claude Code CLI, your Claude subscription", "native — any OpenAI-compatible provider, an API key")
	t.Logf("the engine menu:\n%s", screen)
	d.typeKeys(t, arrowDown)
	t.Logf("the engine menu after arrow-down:\n%s", d.waitFor(t, "> claude"))
	d.typeKeys(t, enter)
	got := <-chosen
	if got.err != nil || got.text != "claude" {
		t.Errorf("Choose returned %q and %v, want %q", got.text, got.err, "claude")
	}
}

func TestRefusedAnswerIsShownUnderTheField(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	if err := s.Header(); err != nil {
		t.Fatal(err)
	}
	asked := make(chan answer, 1)
	go func() {
		token, err := s.Ask(t.Context(), tokenQuestion, refusing)
		asked <- answer{token, err}
	}()
	t.Logf("the token field:\n%s", d.waitFor(t, "Duq", "Personal AI assistant. Setting up this server.",
		"Telegram bot token", "Create a bot with @BotFather and paste its token."))
	d.typeKeys(t, "bad"+enter)
	t.Logf("the refused token:\n%s", d.waitFor(t, "Telegram refused this token."))
	d.typeKeys(t, strings.Repeat(backspace, 3)+"good"+enter)
	got := <-asked
	if got.err != nil || got.text != "good" {
		t.Errorf("Ask returned %q and %v, want %q", got.text, got.err, "good")
	}
}

func TestFailingStepShowsItsOutput(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	failed := errors.New("exit status 1")
	err := s.Step(t.Context(), "Starting Duq", func(_ context.Context, stdout, _ io.Writer) error {
		if _, err := fmt.Fprint(stdout, "boom\n"); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Errorf("Step returned %v, want %v", err, failed)
	}
	t.Logf("the failed step:\n%s", d.waitFor(t, "✗ Starting Duq\nboom"))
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
	t.Logf("the running step:\n%s", d.waitFor(t, "🦆", "Database"))
	close(release)
	if err := <-stepped; err != nil {
		t.Fatal(err)
	}
	if err := s.Done("Duq is installed.", "It has written to you in Telegram."); err != nil {
		t.Fatal(err)
	}
	screen := d.waitFor(t, "✓ Database", "✓ Duq is installed.", "It has written to you in Telegram.")
	t.Logf("the finished step and the closing:\n%s", screen)
	if strings.Contains(screen, "noise") || strings.Contains(screen, "🦆") {
		t.Errorf("the screen shows the output or the duck of a finished step:\n%s", screen)
	}
}

func TestTheClosingWithoutANoteEndsWithItsTitle(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := Styled(d.tty, d.tty, []string{"TERM=xterm-256color"})
	if err := s.Done("Duq is installed.", ""); err != nil {
		t.Fatal(err)
	}
	if raw := d.settled(t); !strings.HasSuffix(raw, "Duq is installed.\r\n") {
		t.Errorf("the closing without a note drew %q, want nothing after its title's line", raw)
	}
}

func TestStepWithoutColoursShowsABrailleSpinner(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := Styled(d.tty, d.tty, []string{"TERM=xterm-256color", "NO_COLOR=1"})
	release := make(chan struct{})
	stepped := make(chan error, 1)
	go func() {
		stepped <- s.Step(t.Context(), "Node", func(context.Context, io.Writer, io.Writer) error {
			<-release
			return nil
		})
	}()
	screen := d.waitFor(t, "Node")
	close(release)
	if err := <-stepped; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(screen, "🦆") || !strings.ContainsAny(screen, "⣾⣽⣻⢿⡿⣟⣯⣷") {
		t.Errorf("the running step without colours is not a braille spinner:\n%s", screen)
	}
}

func TestCtrlCInAQuestionInterrupts(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	chosen := make(chan answer, 1)
	go func() {
		name, err := s.Choose(t.Context(), "Engine", engines)
		chosen <- answer{name, err}
	}()
	d.waitFor(t, "native")
	d.typeKeys(t, ctrlC)
	if got := <-chosen; !errors.Is(got.err, ErrInterrupted) {
		t.Errorf("Choose returned %q and %v, want %v", got.text, got.err, ErrInterrupted)
	}
}

func TestInterruptOfAStepStopsItsCommandAndReturnsTheInterrupt(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.styled()
	// The installer's context, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	var stopped bool
	stepped := make(chan error, 1)
	go func() {
		stepped <- s.Step(ctx, "Starting Duq", func(ctx context.Context, _, _ io.Writer) error {
			<-ctx.Done()
			stopped = true
			return ctx.Err()
		})
	}()
	d.waitFor(t, "Starting Duq")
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

func TestALineWithTheDuckSendsTheTerminalNoQuery(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T, d *display) error{
		"step": func(t *testing.T, d *display) error {
			t.Helper()
			return d.styled().Step(t.Context(), "Database", func(context.Context, io.Writer, io.Writer) error {
				return nil
			})
		},
		"wait": func(t *testing.T, d *display) error {
			t.Helper()
			return d.pairing().Wait(t.Context(), "Waiting for you in Telegram", func(context.Context) (string, error) {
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
			drawn := d.settled(t)
			for _, query := range queries {
				if strings.Contains(drawn, query) {
					t.Errorf("the %s sent the terminal the query %q:\n%q", name, query, drawn)
				}
			}
		})
	}
}

func TestWaitShowsTheLinkAndTheDuckThenTheReturnedLine(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in Telegram", "https://t.me/duq_bot?start=ABCDEFGH"); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	waited := make(chan error, 1)
	go func() {
		waited <- s.Wait(t.Context(), "Waiting for you in Telegram", func(context.Context) (string, error) {
			<-release
			return "Owner: Ann", nil
		})
	}()
	waiting := d.waitFor(t, "Open this link in Telegram:", "https://t.me/duq_bot?start=ABCDEFGH", hint, "🦆",
		"Waiting for you in Telegram")
	t.Logf("the pairing while it waits:\n%s", waiting)
	close(release)
	if err := <-waited; err != nil {
		t.Fatal(err)
	}
	screen := d.waitFor(t, "✓ Owner: Ann")
	t.Logf("the pairing once paired:\n%s", screen)
	if strings.Contains(screen, "Waiting for you in Telegram") {
		t.Errorf("the screen still shows what was waited for:\n%s", screen)
	}
}

func TestInterruptOfAWaitStopsItAndReturnsTheInterrupt(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	// The context of duq pair, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() {
		waited <- s.Wait(ctx, "Waiting for you in Telegram", func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		})
	}()
	d.waitFor(t, "Waiting for you in Telegram")
	interrupt()
	if err := <-waited; !errors.Is(err, context.Canceled) {
		t.Errorf("Wait returned %v, want %v", err, context.Canceled)
	}
}

func TestWaitInterruptedByCtrlCLeavesTheCursorOnALineOfItsOwn(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in Telegram", "https://t.me/duq_bot?start=ABCDEFGH"); err != nil {
		t.Fatal(err)
	}
	// The context of duq pair, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() {
		waited <- s.Wait(ctx, "Waiting for you in Telegram", func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		})
	}()
	d.waitFor(t, "Waiting for you in Telegram")
	interrupt()
	if err := <-waited; !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait returned %v, want %v", err, context.Canceled)
	}
	if _, err := io.WriteString(d.tty, "duq: interrupted\n"); err != nil {
		t.Fatal(err)
	}
	screen := d.waitFor(t, "duq: interrupted")
	if !slices.Contains(strings.Split(screen, "\n"), "duq: interrupted") {
		t.Errorf("the line printed after the interrupted wait shares a row:\n%s", screen)
	}
}
