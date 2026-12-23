package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: Credential status and keeping.
// Pipeline: The credential of the default channel is kept under the name of its kind.
func TestTheCredentialOfTheStandardInputIsKept(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	open := inMemory(identitytest.New(), store)
	env := coreEnvironment(t)
	if r := runCoreWith(t, open, "rev", env, "credential", "--status"); r != (ran{code: programs.StatusNo}) {
		t.Errorf("duq credential --status before keeping left %+v; want %d and nothing printed", r, programs.StatusNo)
	}
	r := runCoreOn(t, open, "abc\n", "rev", env, "credential")
	if r != (ran{}) {
		t.Errorf("duq credential with abc on the standard input left %+v; want 0 and nothing printed", r)
	}
	if r := runCoreWith(t, open, "rev", env, "credential", "--status"); r != (ran{}) {
		t.Errorf("duq credential --status after keeping left %+v; want 0 and nothing printed", r)
	}
	if value, err := store.Get(t.Context(), secrets.Channel(channelName)); err != nil || value != "abc" {
		t.Errorf("Get(channel/%s) after duq credential = %q, %v; want %q, nil", channelName, value, err, "abc")
	}
}

// Pipeline: Empty credential is refused.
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
	open.channels = only(channeladapter.Adapter{Install: &channeladapter.Install{Credential: channeladapter.Credential{
		Check: func(_ context.Context, answer string, _ func(string) (string, bool)) (string, error) {
			if answer != "abc" {
				return "refused", nil
			}
			return "", nil
		},
	}}})
	return open
}

// Pipeline: The status of a kept credential asks no platform.
func TestTheStatusOfAKeptCredentialAsksNoPlatform(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Channel(channelName), "xyz"); err != nil {
		t.Fatal(err)
	}
	open := inMemory(identitytest.New(), store)
	open.channels = only(channeladapter.Adapter{Install: &channeladapter.Install{Credential: channeladapter.Credential{
		Check: func(_ context.Context, answer string, _ func(string) (string, bool)) (string, error) {
			t.Errorf("duq credential --status asked the platform about %q; want no question", answer)
			return "refused", nil
		},
	}}})
	if r := runCoreWith(t, open, "rev", coreEnvironment(t), "credential", "--status"); r != (ran{}) {
		t.Errorf("duq credential --status of a kept credential left %+v; want 0 and nothing printed", r)
	}
}

// Pipeline: A kept credential the platform refuses is asked again.
// Pipeline: The platform accepts only a kept credential.
func TestTheKeptCredentialIsAcceptedWhenThePlatformAcceptsIt(t *testing.T) {
	t.Parallel()
	for kept, want := range map[string]ran{"": {code: programs.StatusNo}, "xyz": {code: programs.StatusNo}, "abc": {}} {
		store := secretstest.New()
		if kept != "" {
			if err := store.Put(t.Context(), secrets.Channel(channelName), kept); err != nil {
				t.Fatal(err)
			}
		}
		if r := runCoreWith(t, checkedChannel(store), "rev", coreEnvironment(t), "credential", "--accepted"); r != want {
			t.Errorf("duq credential --accepted of the kept credential %q left %+v; want %+v", kept, r, want)
		}
	}
}

// Pipeline: Core without a credential does not start.
// Pipeline: The core and the status read the channel's credential by one function.
func TestTheCoreAndTheStatusReadTheChannelsCredentialByOneFunction(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	checked := make(chan string, 1)
	open := inMemory(identitytest.New(), store)
	open.channels = only(channeladapter.Adapter{
		New: func(_ func(string) (string, bool), credential string, _ *slog.Logger) (channeladapter.Checked, error) {
			return nil, errors.New("built from " + credential)
		},
		Install: &channeladapter.Install{Credential: channeladapter.Credential{
			Check: func(_ context.Context, answer string, _ func(string) (string, bool)) (string, error) {
				checked <- answer
				return "", nil
			},
		}},
	})
	env := coreEnvironment(t)
	if r := runCoreWith(t, open, "rev", env, "credential", "--status"); r != (ran{code: programs.StatusNo}) || len(checked) != 0 {
		t.Errorf("duq credential --status without a credential left %+v and asked the platform %d times; want %d, "+
			"nothing printed and no question", r, len(checked), programs.StatusNo)
	}
	none := ran{code: 1, stderr: "duq: the channel " + channelName + " has no credential; run the install command on the server\n"}
	if r := runCoreWith(t, open, "rev", env); r != none {
		t.Errorf("duq without a credential left %+v; want %+v", r, none)
	}
	if err := store.Put(t.Context(), secrets.Channel(channelName), "abc"); err != nil {
		t.Fatal(err)
	}
	if r := runCoreWith(t, open, "rev", env, "credential", "--status"); r != (ran{}) || len(checked) != 0 {
		t.Errorf("duq credential --status with the credential abc left %+v and asked the platform %d times; want 0, "+
			"nothing printed and no question", r, len(checked))
	}
	if r := runCoreWith(t, open, "rev", env, "credential", "--accepted"); r != (ran{}) || len(checked) != 1 || <-checked != "abc" {
		t.Errorf("duq credential --accepted with the credential abc left %+v; want 0, nothing printed and the platform "+
			"asked about abc", r)
	}
	if r, built := runCoreWith(t, open, "rev", env), (ran{code: 1, stderr: "duq: built from abc\n"}); r != built {
		t.Errorf("duq with the credential abc left %+v; want %+v, its channel built from it", r, built)
	}
}

// Pipeline: Credential status of a store that fails.
func TestTheCredentialStatusOfAStoreThatFailsIsTwo(t *testing.T) {
	t.Parallel()
	open := inMemory(identitytest.New(), secretstest.New())
	open.database = func(context.Context, string, string) (database, error) {
		return database{}, errors.New("database unreachable")
	}
	r := runCoreWith(t, open, "rev", coreEnvironment(t), "credential", "--status")
	if r.code != 2 || !strings.Contains(told(r), "database unreachable") {
		t.Errorf("duq credential --status with a failing store left %+v; want 2 and one line of duq: naming database unreachable", r)
	}
}
