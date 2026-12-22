package claude

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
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

// Pipeline: A refused token is shown and asked again without the CLI's sign-in. What is shown and asked again is
// provision.SignIn's loop (signin-retry); the adapter's part is the refusal of the first attempt, whose text is what
// the loop shows, and the second attempt's keeping of the token.
func TestARefusedTokenIsShownAndAskedAgainWithoutTheCLIsSignIn(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	login, commands := attempts(t, credentials, refusedToken, []string{result})

	refused := login(t.Context(), &enginetest.Dialogue{Answers: []string{token[:100]}})

	if refusal := (adapter.RefusalError{}); !errors.As(refused, &refusal) || refused.Error() != "the Claude CLI refused the token" {
		t.Errorf("the first attempt = %v; want a refusal %q", refused, "the Claude CLI refused the token")
	}
	if kept, ok, err := credentials.Load(t.Context()); ok || err != nil {
		t.Errorf("Load() after the refusal = %q, %v, %v; want nothing kept", kept, ok, err)
	}
	err := login(t.Context(), &enginetest.Dialogue{Answers: []string{token}})
	kept, ok, loadErr := credentials.Load(t.Context())
	if err != nil || kept != token || !ok || loadErr != nil {
		t.Errorf("the second attempt = %v, then Load() = %q, %v, %v; want nil and the second token kept", err, kept, ok, loadErr)
	}
	if len(*commands) != 2 {
		t.Errorf("the two attempts started the CLI %d times; want one step each, no sign-in of the CLI", len(*commands))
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
			if c.err == nil && !slices.Equal(given(*commands), []string{token}) {
				t.Errorf("login started the CLI with the tokens %q; want %q", given(*commands), token)
			}
		})
	}
}

// refusedToken is the output of a step of the CLI that refuses its token.
var refusedToken = []string{`{"type":"assistant","error":"authentication_failed","message":{"content":[]}}`, `{"type":"result","is_error":true}`}

// given returns the tokens the commands were started with, in order.
func given(commands []started) []string {
	var tokens []string
	for _, command := range commands {
		for _, v := range command.env {
			if value, found := strings.CutPrefix(v, "CLAUDE_CODE_OAUTH_TOKEN="); found {
				tokens = append(tokens, value)
			}
		}
	}
	return tokens
}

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

// Pipeline: A token pasted as two rows in bracketed paste is kept whole. The field's part, one answer of the two
// rows, is tested beside the field in internal/install/screen; the adapter's part is the answer the field returns.
func TestATokenPastedAsTwoRowsInBracketedPasteIsKeptWhole(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	login, commands := attempts(t, credentials, []string{result})

	err := login(t.Context(), &enginetest.Dialogue{Answers: []string{token[:80] + "  " + token[80:]}})

	kept, ok, loadErr := credentials.Load(t.Context())
	if err != nil || kept != token || !ok || loadErr != nil {
		t.Errorf("login = %v, then Load() = %q, %v, %v; want nil and the whole token kept", err, kept, ok, loadErr)
	}
	if !slices.Equal(given(*commands), []string{token}) {
		t.Errorf("login started the CLI with the tokens %q; want one start with the whole token", given(*commands))
	}
}

// Pipeline: A token pasted as two rows without bracketed paste is never kept cut. The field's part, one answer for
// each row typed with Enter, is tested beside the field in internal/install/screen; the adapter's part is the
// answers the field returns: the first row, the second row, then the whole token.
func TestATokenPastedAsTwoRowsWithoutBracketedPasteIsNeverKeptCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cols int
		// scripts are what the CLI answers each start with; refusals are the attempts' refusals, in order.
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

			var refusals []string
			for _, row := range []string{token[:c.cols], token[c.cols:]} {
				err := login(t.Context(), &enginetest.Dialogue{Answers: []string{row}})
				if refusal := (adapter.RefusalError{}); !errors.As(err, &refusal) {
					t.Fatalf("login(%q) = %v; want a refusal", row, err)
				}
				refusals = append(refusals, err.Error())
			}
			err := login(t.Context(), &enginetest.Dialogue{Answers: []string{token}})

			kept, ok, loadErr := credentials.Load(t.Context())
			if err != nil || kept != token || !ok || loadErr != nil {
				t.Errorf("login = %v, then Load() = %q, %v, %v; want nil and the whole token kept", err, kept, ok, loadErr)
			}
			if !slices.Equal(refusals, c.refusals) {
				t.Errorf("the rows were refused with %q; want %q", refusals, c.refusals)
			}
			if !slices.Equal(given(*commands), c.tokens) {
				t.Errorf("the attempts started the CLI with the tokens %q; want %q", given(*commands), c.tokens)
			}
		})
	}
}

func TestTheSignInWithoutATerminalFailsAtOnce(t *testing.T) {
	t.Parallel()
	in, err := os.Create(filepath.Join(t.TempDir(), "in"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := adapter.Config{Place: adapter.Place{Command: "/nonexistent/claude", Dir: t.TempDir()}}
	err = RuntimeSignIn(t.Context(), cfg, adapter.Terminal{In: in, Out: out, Err: out})
	if closeErr := errors.Join(in.Close(), out.Close()); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, errNoTerminal) {
		t.Errorf("RuntimeSignIn(ctx, cfg, files) = %v; want %v without starting the CLI", err, errNoTerminal)
	}
}
