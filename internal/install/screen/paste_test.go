package screen_test

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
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

// ask asks the token question in the background, with a check that accepts the whole token alone, and returns what
// the check was asked, once the question has ended.
func (f *field) ask(t *testing.T) <-chan []string {
	t.Helper()
	asked := make(chan []string, 1)
	go func() {
		var checked []string
		err := f.signIn.Ask(t.Context(), claudeQuestion, func(_ context.Context, answer string) (string, error) {
			checked = append(checked, answer)
			if withoutSpace(answer) != token {
				return cutRefusal, nil
			}
			return "", nil
		})
		if err != nil {
			t.Errorf("Ask(ctx, %q, check) = %v; want nil", claudeQuestion, err)
		}
		asked <- checked
	}()
	return asked
}

// cutRefusal is the refusal of a token that is not whole.
const cutRefusal = "the token is not whole"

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
	if got := <-asked; len(got) != 1 || withoutSpace(got[0]) != token {
		t.Errorf("the check of %q was asked of %q; want of one answer of the two rows, the whole token but white space", claudeQuestion, got)
	}
}

// Pipeline: A token pasted as two rows without bracketed paste is never kept cut.
func TestATokenPastedAsTwoRowsWithoutBracketedPasteIsNeverKeptCut(t *testing.T) {
	t.Parallel()
	for name, cols := range map[string]int{"first_row_shorter_than_the_rule": 60, "first_row_as_long_as_the_rule": 80} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newField(t, cols)
			asked := f.ask(t)
			f.WaitFor(t, claudeQuestion)
			f.typeKeys(t, token[:cols]+enter)
			f.WaitFor(t, cutRefusal)
			f.typeKeys(t, token[cols:]+enter)
			if got, want := <-asked, []string{token[:cols], token}; !slices.Equal(got, want) {
				t.Errorf("the check of %q was asked of %q; want of the first row, refused, then of the whole token, the second row typed after the first in the field that stays",
					claudeQuestion, got)
			}
		})
	}
}
