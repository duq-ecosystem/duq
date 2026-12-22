package screen_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/install/screen/screentest"
)

// claudeQuestion is the question of the Claude token, which the paste tests answer.
const claudeQuestion = "Paste the token the Claude CLI printed above"

// token is a token of the form the Claude CLI's sign-in prints, 109 characters long.
const token = "sk-ant-oat01-" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA_BB-CC"

// field is Duq's styled sign-in field on a terminal of 30 rows, drawn on a screen, and the keyboard that types into it.
type field struct {
	*screentest.Screen
	signIn   signIn
	keyboard *os.File
}

// newField returns the sign-in field on a terminal of cols columns. Its keys come through a pipe of the system, as a
// terminal's do, so that a field which has ended stops reading them and the next field reads what is typed next.
func newField(t *testing.T, cols int) *field {
	t.Helper()
	keys, keyboard, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(keyboard.Close(), keys.Close()); err != nil {
			t.Errorf("closing the keyboard: %v", err)
		}
	})
	drawn := screentest.New(30, cols)
	display := screen.Display{Terminal: true, Cols: cols, Rows: 30, Profile: colorprofile.ANSI256}
	return &field{Screen: drawn, keyboard: keyboard,
		signIn: screen.ForSignIn(display, keys, drawn, []string{"TERM=xterm-256color"})}
}

// typeKeys types keys into the field.
func (f *field) typeKeys(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(f.keyboard, keys); err != nil {
		t.Fatalf("typing %q: %v", keys, err)
	}
}

// ask asks the token question in the background and returns where its answer arrives.
func (f *field) ask(t *testing.T) <-chan answered {
	t.Helper()
	asked := make(chan answered, 1)
	go func() {
		text, err := f.signIn.Ask(t.Context(), claudeQuestion)
		asked <- answered{text, err}
	}()
	return asked
}

// pasted returns text as a terminal in bracketed paste mode sends it pasted.
func pasted(text string) string { return "\x1b[200~" + text + "\x1b[201~" }

// withoutSpace returns text without its white space.
func withoutSpace(text string) string { return strings.Join(strings.Fields(text), "") }

// Pipeline: A token pasted as two rows in bracketed paste is kept whole.
func TestATokenPastedAsTwoRowsInBracketedPasteIsKeptWhole(t *testing.T) {
	t.Parallel()
	f := newField(t, 80)
	asked := f.ask(t)
	f.WaitFor(t, claudeQuestion)
	f.typeKeys(t, pasted(token[:80]+"\r\n"+token[80:]))
	f.typeKeys(t, enter)
	if got := <-asked; got.err != nil || withoutSpace(got.text) != token {
		t.Errorf("Ask(ctx, %q) = %q, %v; want one answer of the two rows, the whole token but white space, nil",
			claudeQuestion, got.text, got.err)
	}
}

// Pipeline: A token pasted as two rows without bracketed paste is never kept cut.
func TestATokenPastedAsTwoRowsWithoutBracketedPasteIsNeverKeptCut(t *testing.T) {
	t.Parallel()
	for name, cols := range map[string]int{"first_row_shorter_than_the_rule": 60, "first_row_as_long_as_the_rule": 80} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newField(t, cols)
			answers := []string{token[:cols], token[cols:]}
			asked := f.ask(t)
			f.WaitFor(t, claudeQuestion)
			f.typeKeys(t, token[:cols]+enter)
			for i, want := range answers {
				if got := <-asked; got.err != nil || got.text != want {
					t.Fatalf("Ask(ctx, %q) %d = %q, %v; want the row %q, nil", claudeQuestion, i+1, got.text, got.err, want)
				}
				refusal := []string{"the first row is refused", "the second row is refused"}[i]
				if err := f.signIn.Refused(t.Context(), refusal); err != nil {
					t.Fatalf("Refused(ctx, %q) = %v; want nil", refusal, err)
				}
				asked = f.ask(t)
				f.WaitFor(t, "✗ "+refusal)
				if i == 0 {
					f.typeKeys(t, token[cols:]+enter)
				}
			}
			f.typeKeys(t, pasted(token)+enter)
			if got := <-asked; got.err != nil || got.text != token {
				t.Errorf("Ask(ctx, %q) after the rows = %q, %v; want the whole token, nil", claudeQuestion, got.text, got.err)
			}
		})
	}
}
