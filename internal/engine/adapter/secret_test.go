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

// answering is a dialogue that answers its question once with its answer and records the question and what the check
// of the answer returned.
type answering struct {
	answer  string
	asked   []string
	refusal string
}

func (a *answering) Ask(ctx context.Context, question string, check func(context.Context, string) (string, error)) error {
	a.asked = append(a.asked, question)
	var err error
	a.refusal, err = check(ctx, a.answer)
	return err
}

func (*answering) Check(ctx context.Context, run func(context.Context) error) error { return run(ctx) }

func TestTheCheckOfASecretsQuestionKeepsOnlyASecretItAccepts(t *testing.T) {
	t.Parallel()
	errForm, errDown := errors.New("the answer is no secret"), errors.New("the provider is not reachable")
	for _, c := range []struct {
		name    string
		form    func(string) (string, error)
		check   error
		want    error
		refusal string
		checks  int
		kept    string
	}{
		{name: "accepted", checks: 1, kept: "answer"},
		{name: "formed", form: func(a string) (string, error) { return strings.ToUpper(a), nil }, checks: 1, kept: "ANSWER"},
		{name: "refused_by_its_form", form: func(string) (string, error) { return "", errForm }, refusal: "the answer is no secret"},
		{name: "refused_by_its_check", check: RefusalError{Err: errors.New("the secret is refused")}, refusal: "the secret is refused", checks: 1},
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
			if err != c.want || d.refusal != c.refusal { //nolint:errorlint // the question ends with the very error of its check.
				t.Errorf("Login(ctx, cfg, d) = %#v after the refusal %q; want %#v after %q", err, d.refusal, c.want, c.refusal)
			}
			if !slices.Equal(d.asked, []string{"The secret"}) || len(checked) != c.checks {
				t.Errorf("Login asked %q and checked %q; want one question and %d checks", d.asked, checked, c.checks)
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
