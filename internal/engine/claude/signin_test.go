package claude

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/provision"
)

func TestTheTokenQuestionKeepsATokenTheCLIAccepts(t *testing.T) {
	t.Parallel()
	credentials := &enginetest.Credentials{}
	e, commands := scripted(t, credentials, []string{result})
	d := &enginetest.Dialogue{Answers: []string{"sk-pasted"}}

	err := e.login(t.Context(), d)

	token, kept, loadErr := credentials.Load(t.Context())
	if err != nil || token != "sk-pasted" || !kept || loadErr != nil {
		t.Errorf("login(ctx, d) = %v, then Load() = %q, %v, %v; want nil and the token kept", err, token, kept, loadErr)
	}
	if want := []string{"Token the Claude CLI printed above"}; !slices.Equal(d.Asked, want) {
		t.Errorf("login asked %q; want %q", d.Asked, want)
	}
	if len(d.Checked) != 1 || len(*commands) != 1 || !slices.Contains((*commands)[0].env, "CLAUDE_CODE_OAUTH_TOKEN=sk-pasted") {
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
	refused, _ := scripted(t, credentials,
		[]string{`{"type":"assistant","error":"authentication_failed","message":{"content":[]}}`, `{"type":"result","is_error":true}`})
	accepted, _ := scripted(t, credentials, []string{result})
	attempts := []*Engine{refused, accepted}
	s := &refusals{Dialogue: enginetest.Dialogue{Answers: []string{"sk-refused", "sk-accepted"}}}

	err := provision.SignIn(t.Context(), s, func(ctx context.Context, d adapter.Dialogue) error {
		e := attempts[0]
		attempts = attempts[1:]
		return e.login(ctx, d)
	})

	token, kept, loadErr := credentials.Load(t.Context())
	if err != nil || token != "sk-accepted" || !kept || loadErr != nil {
		t.Errorf("SignIn = %v, then Load() = %q, %v, %v; want nil and the second token kept", err, token, kept, loadErr)
	}
	if want := []string{"the Claude CLI refused the token"}; !slices.Equal(s.shown, want) {
		t.Errorf("SignIn showed the refusals %q; want %q", s.shown, want)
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
