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

// signIn runs the sign-in by the token in the dialogue d, with a CLI whose n-th start, each of an engine of its own as
// Login builds one for a check, runs the n-th script. It returns the commands started and the sign-in's error.
func signIn(t *testing.T, credentials adapter.Credentials, d adapter.Dialogue, scripts ...[]string) ([]started, error) {
	t.Helper()
	var built []*[]started
	err := login(t.Context(), adapter.Config{Credentials: credentials}, d, func() *Engine {
		e, commands := scripted(t, credentials, scripts[len(built)])
		built = append(built, commands)
		return e
	})
	var all []started
	for _, commands := range built {
		all = append(all, *commands...)
	}
	return all, err
}

func TestTheTokenQuestionKeepsATokenTheCLIAccepts(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	d := &enginetest.Dialogue{Answers: []string{token}}

	commands, err := signIn(t, credentials, d, recorded(t, "answer"))

	kept, ok, loadErr := credentials.Load(t.Context())
	if err != nil || kept != token || !ok || loadErr != nil {
		t.Errorf("login(ctx, cfg, d) = %v, then Load() = %q, %v, %v; want nil and the token kept", err, kept, ok, loadErr)
	}
	if want := []string{"Paste the token the Claude CLI printed above"}; !slices.Equal(d.Asked, want) {
		t.Errorf("login asked %q; want %q", d.Asked, want)
	}
	if len(commands) != 1 || !slices.Contains(commands[0].env, "CLAUDE_CODE_OAUTH_TOKEN="+token) {
		t.Errorf("login started the CLI as %q; want one start with the token", commands)
	}
}

// Pipeline: A refused token is shown and asked again without the CLI's sign-in.
func TestARefusedTokenIsShownAndAskedAgainWithoutTheCLIsSignIn(t *testing.T) {
	t.Parallel()
	credentials := &keptTokens{}
	d := &enginetest.Dialogue{Answers: []string{token[:100], token}}

	commands, err := signIn(t, credentials, d, refusedToken, recorded(t, "answer"))

	if want := []string{"the Claude CLI refused the token"}; err != nil || !slices.Equal(d.Refused, want) {
		t.Errorf("login(ctx, cfg, d) = %v after the refusals %q; want nil after %q", err, d.Refused, want)
	}
	if !slices.Equal(credentials.saved, []string{token}) {
		t.Errorf("login kept %q; want the second token alone, nothing of the refused one", credentials.saved)
	}
	if !slices.Equal(given(commands), []string{token[:100], token}) {
		t.Errorf("login started the CLI with the tokens %q; want one step for each token, no sign-in of the CLI", given(commands))
	}
}

// keptTokens keeps a secret in memory and records every secret saved.
type keptTokens struct {
	enginetest.Credentials
	saved []string
}

func (k *keptTokens) Save(ctx context.Context, secret string) error {
	k.saved = append(k.saved, secret)
	return k.Credentials.Save(ctx, secret)
}

// token is a token of the form "<CLI> setup-token" prints, 109 characters long.
const token = "sk-ant-oat01-" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA_BB-CC"

// Pipeline: The answer's white space is removed and its form checked.
func TestTheAnswersWhiteSpaceIsRemovedAndItsFormChecked(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		refusal      error
		starts       int
	}{
		// Pipeline: A token pasted as two rows in bracketed paste is kept whole. The field's part, one answer of the two
		// rows, is tested beside the field in internal/install/screen; the adapter's part is the answer the field gives.
		{name: "token_broken_by_white_space", answer: token[:40] + "  " + token[40:80] + "\r\n\t" + token[80:], starts: 1},
		{name: "cut_token", answer: token[:79], refusal: errTokenLength},
		{name: "code_of_the_page", answer: strings.Repeat("c", 90) + "#state", refusal: errTokenPrefix},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			credentials := &enginetest.Credentials{}
			d := &enginetest.Dialogue{Answers: []string{c.answer}}

			commands, err := signIn(t, credentials, d, recorded(t, "answer"))

			kept, ok, loadErr := credentials.Load(t.Context())
			if c.refusal == nil && (err != nil || kept != token || !ok || loadErr != nil) {
				t.Errorf("login = %v, then Load() = %q, %v, %v; want nil and %q kept", err, kept, ok, loadErr, token)
			}
			if c.refusal != nil && (!slices.Equal(d.Refused, []string{c.refusal.Error()}) || ok) {
				t.Errorf("login showed the refusals %q, then kept %v; want the refusal %q and nothing kept", d.Refused, ok, c.refusal)
			}
			if len(commands) != c.starts {
				t.Errorf("login started the CLI %d times; want %d", len(commands), c.starts)
			}
			if c.refusal == nil && !slices.Equal(given(commands), []string{token}) {
				t.Errorf("login started the CLI with the tokens %q; want %q", given(commands), token)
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

// Pipeline: A token pasted as two rows without bracketed paste is never kept cut. The field's part, the first row
// refused under the field that stays, is tested beside the field in internal/install/screen; the adapter's part is
// the answers the field gives its check: a row of the token, then the whole token.
func TestATokenPastedAsTwoRowsWithoutBracketedPasteIsNeverKeptCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cols int
		// scripts are what the CLI answers each start with; refusals are the refusals shown, in order.
		scripts  [][]string
		refusals []string
		tokens   []string
	}{
		{
			name: "first_row_shorter_than_the_rule", cols: 60, scripts: [][]string{recorded(t, "answer")},
			refusals: []string{errTokenLength.Error(), errTokenPrefix.Error()},
			tokens:   []string{token},
		},
		{
			name: "first_row_as_long_as_the_rule", cols: 80, scripts: [][]string{refusedToken, recorded(t, "answer")},
			refusals: []string{errTokenRefused.Error(), errTokenPrefix.Error()},
			tokens:   []string{token[:80], token},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			credentials := &keptTokens{}
			d := &enginetest.Dialogue{Answers: []string{token[:c.cols], token[c.cols:], token}}

			commands, err := signIn(t, credentials, d, c.scripts...)

			if err != nil || !slices.Equal(credentials.saved, []string{token}) {
				t.Errorf("login = %v, keeping %q; want nil and the whole token kept alone", err, credentials.saved)
			}
			if !slices.Equal(d.Refused, c.refusals) {
				t.Errorf("the rows were refused with %q; want %q", d.Refused, c.refusals)
			}
			if !slices.Equal(given(commands), c.tokens) {
				t.Errorf("login started the CLI with the tokens %q; want %q", given(commands), c.tokens)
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
