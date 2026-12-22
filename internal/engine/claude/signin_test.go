package claude

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/install/screen/screentest"
	"github.com/duq-ecosystem/duq/internal/provision"
)

func TestTheTokenQuestionKeepsATokenTheCLIAccepts(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	e, commands := scripted(t, credentials, []string{result})
	d := &enginetest.Dialogue{Answers: []string{token}}

	err := e.login(t.Context(), d)

	kept, ok, loadErr := credentials.Load(t.Context())
	if err != nil || kept != token || !ok || loadErr != nil {
		t.Errorf("login(ctx, d) = %v, then Load() = %q, %v, %v; want nil and the token kept", err, kept, ok, loadErr)
	}
	if want := []string{"Token the Claude CLI printed above"}; !slices.Equal(d.Asked, want) {
		t.Errorf("login asked %q; want %q", d.Asked, want)
	}
	if len(d.Checked) != 1 || len(*commands) != 1 || !slices.Contains((*commands)[0].env, "CLAUDE_CODE_OAUTH_TOKEN="+token) {
		t.Errorf("login checked %v with the starts %q; want one check of one start with the token", d.Checked, *commands)
	}
}

// refusals is a screen of a sign-in that records the refusals it is shown.
type refusals struct {
	enginetest.Dialogue
	shown []string
}

func (r *refusals) Refused(_ context.Context, text string) error {
	r.shown = append(r.shown, text)
	return nil
}

func TestARefusedTokenIsShownAndAskedAgainWithoutTheCLIsSignIn(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	refused, _ := scripted(t, credentials, refusedToken)
	accepted, _ := scripted(t, credentials, []string{result})
	attempts := []*Engine{refused, accepted}
	s := &refusals{Dialogue: enginetest.Dialogue{Answers: []string{token[:100], token}}}

	err := provision.SignIn(t.Context(), s, func(ctx context.Context, d adapter.Dialogue) error {
		e := attempts[0]
		attempts = attempts[1:]
		return e.login(ctx, d)
	})

	kept, ok, loadErr := credentials.Load(t.Context())
	if err != nil || kept != token || !ok || loadErr != nil {
		t.Errorf("SignIn = %v, then Load() = %q, %v, %v; want nil and the second token kept", err, kept, ok, loadErr)
	}
	if want := []string{"the Claude CLI refused the token"}; !slices.Equal(s.shown, want) {
		t.Errorf("SignIn showed the refusals %q; want %q", s.shown, want)
	}
}

// token is a token of the form "<CLI> setup-token" prints, 109 characters long.
const token = "sk-ant-oat01-" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA_BB-CC"

// Pipeline: The answer's white space is removed and its form checked.
func TestTheAnswersWhiteSpaceIsRemovedAndItsFormChecked(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		err          error
		starts       int
	}{
		{name: "token_broken_by_white_space", answer: token[:40] + " " + token[40:80] + "\r\n\t" + token[80:], starts: 1},
		{name: "cut_token", answer: token[:79], err: errTokenLength},
		{name: "code_of_the_page", answer: strings.Repeat("c", 90) + "#state", err: errTokenPrefix},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			credentials := &enginetest.Credentials{}
			e, commands := scripted(t, credentials, []string{result})

			err := e.login(t.Context(), &enginetest.Dialogue{Answers: []string{c.answer}})

			kept, ok, loadErr := credentials.Load(t.Context())
			if c.err == nil && (err != nil || kept != token || !ok || loadErr != nil) {
				t.Errorf("login = %v, then Load() = %q, %v, %v; want nil and %q kept", err, kept, ok, loadErr, token)
			}
			if refusal := (adapter.RefusalError{}); c.err != nil && (!errors.As(err, &refusal) || !errors.Is(err, c.err) || ok) {
				t.Errorf("login = %v, then kept %v; want a refusal %v and nothing kept", err, ok, c.err)
			}
			if len(*commands) != c.starts {
				t.Errorf("login started the CLI %d times; want %d", len(*commands), c.starts)
			}
		})
	}
}

// refusedToken is the output of a step of the CLI that refuses its token.
var refusedToken = []string{`{"type":"assistant","error":"authentication_failed","message":{"content":[]}}`, `{"type":"result","is_error":true}`}

// field is Duq's styled sign-in field on a terminal of 30 rows, drawn on a screen, and the keyboard that types into it.
type field struct {
	*screentest.Screen
	signIn   provision.Screen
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

// pasted returns text as a terminal in bracketed paste mode sends it pasted.
func pasted(text string) string { return "\x1b[200~" + text + "\x1b[201~" }

// attempts returns the attempts of a sign-in, each on an engine of its own as Login builds one, whose n-th start of the
// CLI over all of them runs the n-th script, and the commands they started.
func attempts(t *testing.T, credentials adapter.Credentials, scripts ...[]string) (func(context.Context, adapter.Dialogue) error, *[]started) {
	t.Helper()
	var all []started
	return func(ctx context.Context, d adapter.Dialogue) error {
		e, commands := scripted(t, credentials, scripts[len(all):]...)
		err := e.login(ctx, d)
		all = append(all, *commands...)
		return err
	}, &all
}

// Pipeline: A token pasted as two rows in bracketed paste is kept whole.
func TestATokenPastedAsTwoRowsInBracketedPasteIsKeptWhole(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	login, commands := attempts(t, credentials, []string{result})
	f := newField(t, 80)
	signedIn := make(chan error, 1)
	go func() { signedIn <- provision.SignIn(t.Context(), f.signIn, login) }()

	f.WaitFor(t, tokenQuestion)
	f.typeKeys(t, pasted(token[:80]+"\r\n"+token[80:]))
	f.typeKeys(t, "\r")

	err := <-signedIn
	kept, ok, loadErr := credentials.Load(t.Context())
	if err != nil || kept != token || !ok || loadErr != nil {
		t.Errorf("SignIn = %v, then Load() = %q, %v, %v; want nil and the whole token kept", err, kept, ok, loadErr)
	}
	if len(*commands) != 1 || !slices.Contains((*commands)[0].env, "CLAUDE_CODE_OAUTH_TOKEN="+token) {
		t.Errorf("SignIn started the CLI with %q; want one start with the whole token", *commands)
	}
}

// Pipeline: A token pasted as two rows without bracketed paste is never kept cut.
func TestATokenPastedAsTwoRowsWithoutBracketedPasteIsNeverKeptCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cols int
		// scripts are what the CLI answers each start with; refusals are what the field shows, in order.
		scripts  [][]string
		refusals []string
		tokens   []string
	}{
		{
			name: "first_row_shorter_than_the_rule", cols: 60, scripts: [][]string{{result}},
			refusals: []string{errTokenLength.Error(), errTokenPrefix.Error()},
			tokens:   []string{token},
		},
		{
			name: "first_row_as_long_as_the_rule", cols: 80, scripts: [][]string{refusedToken, {result}},
			refusals: []string{errTokenRefused.Error(), errTokenPrefix.Error()},
			tokens:   []string{token[:80], token},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			credentials := &enginetest.Credentials{}
			login, commands := attempts(t, credentials, c.scripts...)
			f := newField(t, c.cols)
			signedIn := make(chan error, 1)
			go func() { signedIn <- provision.SignIn(t.Context(), f.signIn, login) }()

			f.WaitFor(t, tokenQuestion)
			f.typeKeys(t, token[:c.cols]+"\r")
			f.WaitFor(t, "✗ "+c.refusals[0])
			f.typeKeys(t, token[c.cols:]+"\r")
			f.WaitFor(t, "✗ "+c.refusals[1])
			f.typeKeys(t, pasted(token)+"\r")

			err := <-signedIn
			kept, ok, loadErr := credentials.Load(t.Context())
			if err != nil || kept != token || !ok || loadErr != nil {
				t.Errorf("SignIn = %v, then Load() = %q, %v, %v; want nil and the whole token kept", err, kept, ok, loadErr)
			}
			var tokens []string
			for _, command := range *commands {
				for _, v := range command.env {
					if value, found := strings.CutPrefix(v, "CLAUDE_CODE_OAUTH_TOKEN="); found {
						tokens = append(tokens, value)
					}
				}
			}
			if !slices.Equal(tokens, c.tokens) {
				t.Errorf("SignIn started the CLI with the tokens %q; want %q", tokens, c.tokens)
			}
		})
	}
}

func TestTheSignInWithoutATerminalFailsAtOnce(t *testing.T) {
	t.Parallel()
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cfg := adapter.Config{Place: adapter.Place{Command: "/nonexistent/claude", Dir: t.TempDir()}}
	err = RuntimeSignIn(t.Context(), cfg, adapter.Terminal{In: in, Out: out, Err: out})
	if closeErr := errors.Join(in.Close(), out.Close()); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, errNoTerminal) {
		t.Errorf("RuntimeSignIn(ctx, cfg, pipes) = %v; want %v without starting the CLI", err, errNoTerminal)
	}
}
