package adapter

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// kept is a keeper of a sign-in in memory.
type kept struct {
	secret string
	ok     bool
	err    error
}

func (k *kept) Load(context.Context) (string, bool, error) { return k.secret, k.ok, k.err }

func (k *kept) Save(_ context.Context, secret string) error {
	k.secret, k.ok = secret, true
	return nil
}

func (k *kept) Remove(context.Context) error {
	k.secret, k.ok = "", false
	return nil
}

// answering is a dialogue that answers every question with its answer and records the questions and the checks.
type answering struct {
	answer  string
	asked   []string
	checked []error
}

func (a *answering) Ask(_ context.Context, question string) (string, error) {
	a.asked = append(a.asked, question)
	return a.answer, nil
}

func (a *answering) Check(ctx context.Context, run func(context.Context) error) error {
	err := run(ctx)
	a.checked = append(a.checked, err)
	return err
}

func TestAnAttemptOfASignInByASecretKeepsOnlyASecretItsCheckAccepts(t *testing.T) {
	t.Parallel()
	errForm, errDown := errors.New("the answer is no secret"), errors.New("the provider is not reachable")
	refused := RefusalError{Err: errors.New("the secret is refused")}
	for _, c := range []struct {
		name   string
		form   func(string) (string, error)
		check  error
		want   error
		checks int
		kept   string
	}{
		{name: "accepted", checks: 1, kept: "answer"},
		{name: "formed", form: func(a string) (string, error) { return strings.ToUpper(a), nil }, checks: 1, kept: "ANSWER"},
		{name: "refused_by_its_form", form: func(string) (string, error) { return "", errForm }, want: RefusalError{Err: errForm}},
		{name: "refused_by_its_check", check: refused, want: refused, checks: 1},
		{name: "failed", check: errDown, want: errDown, checks: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			credentials, d := &kept{}, &answering{answer: "answer"}
			var checked []string
			s := Secret{Question: "The secret", Form: c.form, Check: func(_ context.Context, secret string) error {
				checked = append(checked, secret)
				return c.check
			}}

			err := s.Login(t.Context(), Config{Credentials: credentials}, d)

			if err != c.want { //nolint:errorlint // the attempt ends with the very error of its form or of its check.
				t.Errorf("Login(ctx, cfg, d) = %#v; want %#v", err, c.want)
			}
			if !slices.Equal(d.asked, []string{"The secret"}) || len(d.checked) != c.checks || len(checked) != c.checks {
				t.Errorf("Login asked %q, ran %d checks of the dialogue and checked %q; want one question and %d checks", d.asked, len(d.checked), checked, c.checks)
			}
			if credentials.secret != c.kept || credentials.ok != (c.kept != "") {
				t.Errorf("after Login the secret %q is kept: %v; want %q", credentials.secret, credentials.ok, c.kept)
			}
			if c.kept != "" && !slices.Equal(checked, []string{c.kept}) {
				t.Errorf("Login checked %q; want the secret it kept, %q", checked, c.kept)
			}
		})
	}
}

func TestWithoutAKeptSecretTheEngineIsSignedOut(t *testing.T) {
	t.Parallel()
	errStore := errors.New("the store is broken")
	for _, c := range []struct {
		name string
		kept kept
		want string
		err  error
	}{
		{name: "kept", kept: kept{secret: "secret", ok: true}, want: "secret"},
		{name: "none", err: engine.ErrSignedOut},
		{name: "failed", kept: kept{err: errStore}, err: errStore},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			secret, err := Config{Credentials: &c.kept}.KeptSecret(t.Context())
			if secret != c.want || !errors.Is(err, c.err) {
				t.Errorf("KeptSecret(ctx) = %q, %v; want %q, %v", secret, err, c.want, c.err)
			}
		})
	}
}
