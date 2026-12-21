// Package screentest is a terminal emulator that what a program draws is written to, read by the tests of the
// installer's screens and of test/compose: a styled screen draws by moving the cursor, so what it shows is read off
// the emulator, not out of its output. Imported by tests only.
package screentest

import (
	"strings"
	"sync"
	"testing"

	"github.com/vito/midterm"
)

// Screen is the screen of a terminal of a size; what is written to it is drawn.
type Screen struct {
	mu      sync.Mutex
	changed *sync.Cond
	vt      *midterm.Terminal
	// raw is every byte drawn.
	raw    strings.Builder
	closed bool
}

// New returns the empty screen of rows and cols.
func New(rows, cols int) *Screen {
	s := &Screen{vt: midterm.NewTerminal(rows, cols)}
	s.changed = sync.NewCond(&s.mu)
	return s
}

// Write draws p.
func (s *Screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed.Broadcast()
	s.raw.Write(p)
	return s.vt.Write(p)
}

// Close ends what is drawn: a wait for a text the screen does not hold fails.
func (s *Screen) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.changed.Broadcast()
}

// Raw returns every byte drawn.
func (s *Screen) Raw() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.raw.String()
}

// Rows returns the rows of the screen, each as wide as the screen.
func (s *Screen) Rows() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := make([]string, 0, len(s.vt.Content))
	for _, row := range s.vt.Content {
		rows = append(rows, string(row))
	}
	return rows
}

// Text returns the rows of the screen without the spaces at their ends.
func (s *Screen) Text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text()
}

func (s *Screen) text() string {
	rows := make([]string, 0, len(s.vt.Content))
	for _, row := range s.vt.Content {
		rows = append(rows, strings.TrimRight(string(row), " "))
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n")
}

// WaitFor waits until the screen holds every one of texts and returns its text.
func (s *Screen) WaitFor(t *testing.T, texts ...string) string {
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

// UntilClosed waits until what is drawn has ended and returns the text of the screen.
func (s *Screen) UntilClosed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for !s.closed {
		s.changed.Wait()
	}
	return s.text()
}
