package e2e

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/vito/midterm"
	"golang.org/x/sys/unix"
)

// terminalScreen is what a program draws on a pseudo-terminal, read with a terminal emulator.
type terminalScreen struct {
	mu      sync.Mutex
	changed *sync.Cond
	vt      *midterm.Terminal
	closed  bool
}

// text returns the rows of the screen without the spaces at their ends.
func (s *terminalScreen) text() string {
	rows := make([]string, 0, len(s.vt.Content))
	for _, row := range s.vt.Content {
		rows = append(rows, strings.TrimRight(string(row), " "))
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n")
}

// waitFor waits until the screen holds every one of texts and returns it.
func (s *terminalScreen) waitFor(t *testing.T, texts ...string) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		text := s.text()
		missing := false
		for _, want := range texts {
			missing = missing || !strings.Contains(text, want)
		}
		if !missing {
			return text
		}
		if s.closed {
			t.Fatalf("the screen holds no %q:\n%s", texts, text)
		}
		s.changed.Wait()
	}
}

func TestCtrlCAtTheStyledCredentialFieldAfterTheChannelMenuEndsTheInstaller(t *testing.T) {
	keyboard, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(tty, &pty.Winsize{Rows: 30, Cols: 100}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary(t, "duq"), "install", "--dir", t.TempDir())
	cmd.Env = append(raceOptions(), "HOME="+t.TempDir(), "TERM=xterm-256color")
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	screen := &terminalScreen{vt: midterm.NewTerminal(30, 100)}
	screen.changed = sync.NewCond(&screen.mu)
	read := make(chan struct{})
	go func() {
		defer close(read)
		buf := make([]byte, 4096)
		for {
			n, err := keyboard.Read(buf)
			screen.mu.Lock()
			if _, werr := screen.vt.Write(buf[:n]); werr != nil {
				t.Error(werr)
			}
			screen.closed = err != nil
			screen.changed.Broadcast()
			screen.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	names, pairings := offeredChannels(t)
	t.Logf("the channel menu:\n%s", screen.waitFor(t, "Duq", "Personal AI assistant. Setting up this server.", "Channel",
		names[0]+" — "+pairings[0].Description))
	if _, err := io.WriteString(keyboard, "\r"); err != nil {
		t.Fatal(err)
	}
	credential := pairings[0].Credential
	t.Logf("the credential field:\n%s", screen.waitFor(t, credential.Title, credential.Description))
	if _, err := io.WriteString(keyboard, "\x03"); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 130 {
		t.Errorf("the installer ended with %v, want the exit status 130", err)
	}
	if !strings.HasSuffix(stderr.String(), "duq: interrupted\n") {
		t.Errorf("standard error is %q, want it to end with %q", stderr.String(), "duq: interrupted\n")
	}
	termios, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if termios.Lflag&(unix.ECHO|unix.ICANON) != unix.ECHO|unix.ICANON {
		t.Errorf("the terminal is left without echo or line editing: lflag %#o", termios.Lflag)
	}
	if err := errors.Join(tty.Close(), closeAfterRead(keyboard, read)); err != nil {
		t.Error(err)
	}
}

// closeAfterRead waits until the read of the controlling side of a pseudo-terminal has ended and closes it.
func closeAfterRead(keyboard *os.File, read <-chan struct{}) error {
	<-read
	return keyboard.Close()
}
