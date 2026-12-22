package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheCredentialOfTheStandardInputIsKept(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	r := runCoreOn(t, inMemory(identitytest.New(), store), "abc\n", "rev", coreEnvironment(t), "credential")
	if r != (ran{}) {
		t.Errorf("duq credential with abc on the standard input left %+v; want 0 and nothing printed", r)
	}
	if value, err := store.Get(t.Context(), secrets.Channel(channelName)); err != nil || value != "abc" {
		t.Errorf("Get(channel/%s) after duq credential = %q, %v; want %q, nil", channelName, value, err, "abc")
	}
}

func TestAnEmptyCredentialIsRefused(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	r := runCoreOn(t, inMemory(identitytest.New(), store), "", "rev", coreEnvironment(t), "credential")
	if want := (ran{code: 1, stderr: "duq: the credential is empty\n"}); r != want {
		t.Errorf("duq credential with an empty standard input left %+v; want %+v", r, want)
	}
	if value, err := store.Get(t.Context(), secrets.Channel(channelName)); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(channel/%s) after duq credential = %q, %v; want %v", channelName, value, err, secrets.ErrNotFound)
	}
}

func TestTheCredentialStatusWithoutACredentialIsThree(t *testing.T) {
	t.Parallel()
	r := runCoreWith(t, inMemory(identitytest.New(), secretstest.New()), "rev", coreEnvironment(t), "credential", "--status")
	if r != (ran{code: 3}) {
		t.Errorf("duq credential --status without a credential left %+v; want 3 and nothing printed", r)
	}
}

// checkedChannel returns what the core opens outside its process with the store and a channel of the test whose
// check accepts the credential abc and refuses any other.
func checkedChannel(store secrets.Store) outside {
	open := inMemory(identitytest.New(), store)
	open.channels = func(string, http.RoundTripper) (channeladapter.Adapter, error) {
		return channeladapter.Adapter{Install: &channeladapter.Install{Credential: channeladapter.Credential{
			Check: func(_ context.Context, answer string, _ func(string) (string, bool)) (string, error) {
				if answer != "abc" {
					return "refused", nil
				}
				return "", nil
			},
		}}}, nil
	}
	return open
}

func TestTheCredentialStatusOfACredentialThePlatformRefusesIsThree(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Channel(channelName), "xyz"); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, checkedChannel(store), "rev", coreEnvironment(t), "credential", "--status")
	if r != (ran{code: 3}) {
		t.Errorf("duq credential --status of a refused credential left %+v; want 3 and nothing printed", r)
	}
}

func TestTheCredentialStatusOfACredentialThePlatformAcceptsIsZero(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Channel(channelName), "abc"); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, checkedChannel(store), "rev", coreEnvironment(t), "credential", "--status")
	if r != (ran{}) {
		t.Errorf("duq credential --status of an accepted credential left %+v; want 0 and nothing printed", r)
	}
}

func TestTheCredentialStatusOfAStoreThatFailsIsTwo(t *testing.T) {
	t.Parallel()
	open := inMemory(identitytest.New(), secretstest.New())
	open.database = func(context.Context, string, string) (database, error) {
		return database{}, errors.New("database unreachable")
	}
	r := runCoreWith(t, open, "rev", coreEnvironment(t), "credential", "--status")
	if r.code != 2 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 ||
		!strings.HasSuffix(r.stderr, "\n") || !strings.Contains(r.stderr, "database unreachable") {
		t.Errorf("duq credential --status with a failing store left %+v; want 2 and one line of duq: naming database unreachable", r)
	}
}
