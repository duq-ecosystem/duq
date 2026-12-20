package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheCredentialOfTheStandardInputIsKept(t *testing.T) {
	t.Parallel()
	store := secretstest.NewMemory()
	r := runCoreOn(t, inMemory(identitytest.New(), store), "abc\n", "rev", coreEnvironment(t), "credential")
	if r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("duq credential exited with %d, stdout %q, stderr %q; want 0 and nothing printed", r.code, r.stdout, r.stderr)
	}
	if value, err := store.Get(t.Context(), "channel/telegram"); err != nil || value != "abc" {
		t.Errorf("the store holds %q, %v under channel/telegram; want %q", value, err, "abc")
	}
}

func TestAnEmptyCredentialIsRefused(t *testing.T) {
	t.Parallel()
	store := secretstest.NewMemory()
	r := runCoreOn(t, inMemory(identitytest.New(), store), "", "rev", coreEnvironment(t), "credential")
	assertExit(t, r, 1, "duq: the credential is empty")
	if value, err := store.Get(t.Context(), "channel/telegram"); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("the store holds %q, %v under channel/telegram; want ErrNotFound", value, err)
	}
}

func TestTheCredentialStatusWithoutACredential(t *testing.T) {
	t.Parallel()
	r := runCoreWith(t, inMemory(identitytest.New(), secretstest.NewMemory()), "rev", coreEnvironment(t), "credential", "--status")
	if r.code != 1 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("duq credential --status exited with %d, stdout %q, stderr %q; want 1 and nothing printed", r.code, r.stdout, r.stderr)
	}
}

// checkedChannel returns what the core opens outside its process with the store and a channel telegram of the test
// whose check accepts the credential abc and refuses any other.
func checkedChannel(store secrets.Store) outside {
	open := inMemory(identitytest.New(), store)
	open.channels = func(string) (channel.Adapter, error) {
		return channel.Adapter{Pairing: &channel.Install{Credential: channel.Credential{
			Check: func(_ context.Context, answer string, _ func(context.Context, string) (string, error), _ http.RoundTripper) (string, error) {
				if answer != "abc" {
					return "refused", nil
				}
				return "", nil
			},
		}}}, nil
	}
	return open
}

func TestAKeptCredentialThePlatformRefusesIsAskedAgain(t *testing.T) {
	t.Parallel()
	store := secretstest.NewMemory()
	if err := store.Put(t.Context(), "channel/telegram", "xyz"); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, checkedChannel(store), "rev", coreEnvironment(t), "credential", "--status")
	if r.code != 1 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("duq credential --status exited with %d, stdout %q, stderr %q; want 1 and nothing printed", r.code, r.stdout, r.stderr)
	}
}

func TestTheCredentialStatusAndKeeping(t *testing.T) {
	t.Parallel()
	store := secretstest.NewMemory()
	env := coreEnvironment(t)
	if r := runCoreWith(t, checkedChannel(store), "rev", env, "credential", "--status"); r.code != 1 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("the first status exited with %d, stdout %q, stderr %q; want 1 and nothing printed", r.code, r.stdout, r.stderr)
	}
	if r := runCoreOn(t, checkedChannel(store), "abc\n", "rev", env, "credential"); r.code != 0 {
		t.Fatalf("duq credential exited with %d, stderr %q; want 0", r.code, r.stderr)
	}
	if r := runCoreWith(t, checkedChannel(store), "rev", env, "credential", "--status"); r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("the second status exited with %d, stdout %q, stderr %q; want 0 and nothing printed", r.code, r.stdout, r.stderr)
	}
	if value, err := store.Get(t.Context(), "channel/telegram"); err != nil || value != "abc" {
		t.Errorf("the store holds %q, %v under channel/telegram; want %q", value, err, "abc")
	}
}

func TestTheCredentialStatusOfAStoreThatFails(t *testing.T) {
	t.Parallel()
	open := inMemory(identitytest.New(), secretstest.NewMemory())
	open.database = func(context.Context, *pgxpool.Config) (database, error) {
		return database{}, errors.New("database unreachable")
	}
	r := runCoreWith(t, open, "rev", coreEnvironment(t), "credential", "--status")
	if r.code != 2 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 {
		t.Fatalf("duq credential --status exited with %d, stderr %q; want 2 and one line that starts with %q", r.code, r.stderr, "duq: ")
	}
}

func TestExtraArgumentAfterCredential(t *testing.T) {
	t.Parallel()
	assertExit(t, runCore(t, "rev", coreEnvironment(t), "credential", "extra"), 1, "duq: unexpected argument: extra")
}
