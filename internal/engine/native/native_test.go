package native

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var resp completionResponse
	if err := json.Unmarshal([]byte(`{"choices":[{"message":{"content":"pong"},"finish_reason":"stop"}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	if _, err := resp.reply(); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("reply returned %v, want %v", err, engine.ErrNoUsage)
	}
}

// unreachable returns the configuration of a provider whose address is a port nothing listens on, so that a check of
// a key fails at once.
func unreachable(t *testing.T) engine.Config {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return engine.Config{URL: "http://" + addr, Timeout: time.Minute}
}

// ownerTerminal returns the two sides of a terminal: the side the owner's keyboard writes to and the screen reads
// from, and the side a program reads and writes.
func ownerTerminal(t *testing.T) (keyboard, program *os.File) {
	t.Helper()
	keyboard, program, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(program.Close(), keyboard.Close()); err != nil {
			t.Error(err)
		}
	})
	return keyboard, program
}

// screen collects what the program side of a terminal shows.
type screen struct {
	chunks chan string
	shown  strings.Builder
}

func watch(keyboard *os.File) *screen {
	s := &screen{chunks: make(chan string)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := keyboard.Read(buf)
			if err != nil {
				return
			}
			s.chunks <- string(buf[:n])
		}
	}()
	return s
}

// until waits until the screen has shown text.
func (s *screen) until(t *testing.T, text string) {
	t.Helper()
	for !strings.Contains(s.shown.String(), text) {
		select {
		case chunk := <-s.chunks:
			s.shown.WriteString(chunk)
		case <-t.Context().Done():
			t.Fatalf("the screen showed %q, never %q", s.shown.String(), text)
		}
	}
}

// signIn runs Login on the program side of a terminal, types input on the keyboard once the prompt is shown, and
// returns everything the screen showed until Login returned and the error of Login.
func signIn(t *testing.T, input string) (string, error) {
	t.Helper()
	keyboard, program := ownerTerminal(t)
	s := watch(keyboard)
	cfg := unreachable(t)
	done := make(chan error, 1)
	go func() {
		done <- Login(t.Context(), cfg, engine.Stdio{In: program, Out: program, Err: io.Discard})
	}()
	s.until(t, "API key of the model provider: ")
	if _, err := keyboard.WriteString(input); err != nil {
		t.Fatal(err)
	}
	err := <-done
	const end = "<end of the sign-in>"
	if _, err := program.WriteString(end); err != nil {
		t.Fatal(err)
	}
	s.until(t, end)
	return s.shown.String(), err
}

func TestKeyPromptShowsTheTypedKey(t *testing.T) {
	shown, err := signIn(t, "sk-typed\r")
	if !strings.Contains(shown, "sk-typed") {
		t.Fatalf("the screen showed %q, without the typed key", shown)
	}
	var dial *net.OpError
	if !errors.As(err, &dial) {
		t.Fatalf("Login returned %v, want the failure of asking the unreachable provider about the key", err)
	}
}

func TestPastedKeyArrivesWithoutThePasteMarkers(t *testing.T) {
	keyboard, program := ownerTerminal(t)
	if _, err := keyboard.WriteString("\x1b[200~sk-pasted\x1b[201~\r"); err != nil {
		t.Fatal(err)
	}
	key, err := lineReader(program, program, "API key of the model provider: ")()
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-pasted" {
		t.Fatalf("the key read is %q, want %q", key, "sk-pasted")
	}
}

func TestControlKeyAloneIsAskedAgainWithoutAskingTheProvider(t *testing.T) {
	// Ctrl+V of a terminal that does not paste on it, Enter, then Ctrl+D, which ends the answers.
	shown, err := signIn(t, "\x16\r\x04")
	if !errors.Is(err, errNoKey) {
		t.Fatalf("Login returned %v, want %v after the question was asked again", err, errNoKey)
	}
	if got := strings.Count(shown, "API key of the model provider: "); got != 2 {
		t.Fatalf("the question was asked %d times, want 2: %q", got, shown)
	}
}

func TestCtrlCAtTheKeyQuestionInterruptsTheSignIn(t *testing.T) {
	keyboard, program := ownerTerminal(t)
	s := watch(keyboard)
	done := make(chan error, 1)
	go func() {
		done <- Login(t.Context(), unreachable(t), engine.Stdio{In: program, Out: program, Err: io.Discard})
	}()
	s.until(t, "API key of the model provider: ")
	if _, err := keyboard.WriteString("sk-\x03"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, engine.ErrInterrupted) {
		t.Fatalf("Login returned %v, want %v", err, engine.ErrInterrupted)
	}
	termios, err := unix.IoctlGetTermios(int(program.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if termios.Lflag&(unix.ECHO|unix.ICANON|unix.ISIG) != unix.ECHO|unix.ICANON|unix.ISIG {
		t.Errorf("the terminal is left without echo, line editing or signals: lflag %#o", termios.Lflag)
	}
}

func TestCtrlCAtTheKeyQuestionEndsItsLine(t *testing.T) {
	shown, err := signIn(t, "sk-\x03")
	if !errors.Is(err, engine.ErrInterrupted) {
		t.Fatalf("Login returned %v, want %v", err, engine.ErrInterrupted)
	}
	if !strings.Contains(shown, "sk-\r\n") {
		t.Fatalf("the screen showed %q: what is printed after the sign-in is not on a line of its own", shown)
	}
}

func TestEmptyKeyIsAskedAgainWithoutAskingTheProvider(t *testing.T) {
	var out bytes.Buffer
	err := Login(t.Context(), unreachable(t), engine.Stdio{In: strings.NewReader("\n"), Out: &out, Err: io.Discard})
	if !errors.Is(err, errNoKey) {
		t.Fatalf("Login returned %v, want the error of no answer after the question was asked again", err)
	}
	if got := strings.Count(out.String(), "API key of the model provider: "); got != 2 {
		t.Fatalf("the question was asked %d times, want 2: %q", got, out.String())
	}
}
