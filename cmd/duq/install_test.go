package main

import (
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/vito/midterm"
	"golang.org/x/sys/unix"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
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

// offeredChannels returns the registered channel adapters that implement the pairing, in the order of their names:
// the options of the installer's question Channel.
func offeredChannels(t *testing.T) ([]string, []*channel.Install) {
	t.Helper()
	var names []string
	var pairings []*channel.Install
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Pairing != nil {
			names = append(names, name)
			pairings = append(pairings, adapter.Pairing)
		}
	}
	if len(names) == 0 {
		t.Fatal("no channel adapter implements the pairing")
	}
	return names, pairings
}

func TestCtrlCAtTheStyledCredentialFieldAfterTheChannelMenuEndsTheInstaller(t *testing.T) {
	t.Parallel()
	keyboard, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := pty.Setsize(tty, &pty.Winsize{Rows: 30, Cols: 100}); err != nil {
		t.Fatal(err)
	}
	stderr := create(t, filepath.Join(t.TempDir(), "stderr"))
	env := map[string]string{"HOME": t.TempDir(), "TERM": "xterm-256color"}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	code := make(chan int, 1)
	go func() {
		code <- run(program{revision: "rev", env: lookup, in: tty, out: tty, err: stderr, open: closedOutside(t)},
			[]string{"install", "--dir", t.TempDir()})
	}()
	screen := &terminalScreen{vt: midterm.NewTerminal(30, 100)}
	screen.changed = sync.NewCond(&screen.mu)
	drawn := make(chan struct{})
	go func() {
		defer close(drawn)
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

	if got := <-code; got != 130 {
		t.Errorf("the installer ended with %d, want the exit status 130", got)
	}
	if got := read(t, stderr.Name()); !strings.HasSuffix(got, "duq: interrupted\n") {
		t.Errorf("standard error is %q, want it to end with %q", got, "duq: interrupted\n")
	}
	termios, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if termios.Lflag&(unix.ECHO|unix.ICANON) != unix.ECHO|unix.ICANON {
		t.Errorf("the terminal is left without echo or line editing: lflag %#o", termios.Lflag)
	}
	if err := tty.Close(); err != nil {
		t.Error(err)
	}
	<-drawn
	if err := keyboard.Close(); err != nil {
		t.Error(err)
	}
}
