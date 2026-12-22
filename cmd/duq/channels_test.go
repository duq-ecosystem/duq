package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// strangersReply is what a channel of these tests records when the core answers the stranger nobody.
const strangersReply = "send nobody: This is a private assistant. It does not talk to strangers."

// stage is a core of the tests whose registry holds channels in memory and whose default channel is one.
type stage struct {
	program program
	// channels are the channels in memory by name, and views what the adapter of each builds; the channel itself
	// when views names none.
	channels map[string]*channeltest.Channel
	views    map[string]channeladapter.Checked
	journal  journal.Journal
	mu       sync.Mutex
	built    []string
}

// staged returns the core whose registry holds the channels in memory of the names, with a kept credential of each
// name of credentials and an owner who has the account 42, at the address at-<name>, in each name of accounts.
func staged(t *testing.T, names, credentials, accounts []string) *stage {
	t.Helper()
	s := &stage{channels: map[string]*channeltest.Channel{}, views: map[string]channeladapter.Checked{}, journal: journaltest.New()}
	ids, store := identitytest.New(), secretstest.New()
	for _, name := range accounts {
		if err := ids.PairOwner(t.Context(), identity.Account{Channel: name, ExternalID: "42", Address: "at-" + name}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range credentials {
		if err := store.Put(t.Context(), secrets.Channel(name), "credential"); err != nil {
			t.Fatal(err)
		}
	}
	adapters := map[string]channeladapter.Adapter{}
	for _, name := range names {
		s.channels[name] = channeltest.New(name)
		adapters[name] = channeladapter.Adapter{New: func(func(string) (string, bool), string, *slog.Logger) (channeladapter.Checked, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.built = append(s.built, name)
			if view, ok := s.views[name]; ok {
				return view, nil
			}
			return s.channels[name], nil
		}}
	}
	open := serving(t).open
	open.channels = func(http.RoundTripper) map[string]channeladapter.Adapter { return adapters }
	served := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := served(ctx, dsn, key)
		db.identity, db.secrets, db.journal = ids, store, s.journal
		return db, err
	}
	s.program = coreProgram(t, open, "", "rev", with(coreEnvironment(t), "DUQ_DEFAULT_CHANNEL", "one"))
	return s
}

// start runs the core in the bubble of the test until everything waits; stop ends it and returns what it returned.
func (s *stage) start(t *testing.T) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- s.program.run(ctx, nil) }()
	synctest.Wait()
	return func() error {
		cancel()
		return <-ended
	}
}

// names returns the names of the channels the core built, in the order it built them.
func (s *stage) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.built)
}

// receives reports whether the core answers a stranger in the channel name, which it must run.
func (s *stage) receives(t *testing.T, name string) bool {
	t.Helper()
	ch := s.channels[name]
	if err := ch.Hand(channel.Inbound{ID: "1", Sender: "nobody", Address: "nobody", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	return slices.Contains(ch.Calls(), strangersReply)
}

func TestTheCoreRunsTheChannelsThatAreAdded(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		accounts []string
		want     []string
	}{
		{name: "Pipeline_The_core_is_given_every_added_channel", accounts: []string{"one", "two", "three"}, want: []string{"one", "two"}},
		{name: "Pipeline_A_channel_without_an_account_of_the_owner_is_not_run", accounts: []string{"one"}, want: []string{"one"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				s := staged(t, []string{"one", "two", "three"}, []string{"one", "two"}, c.accounts)
				stop := s.start(t)

				if got := s.names(); !slices.Equal(got, c.want) {
					t.Fatalf("the core built the channels %q; want %q", got, c.want)
				}
				for _, name := range c.want {
					if !s.receives(t, name) {
						t.Errorf("the channel %s was called %q; want the core to receive from it", name, s.channels[name].Calls())
					}
				}
				if err := stop(); err != nil {
					t.Errorf("the core ended with %v; want no error", err)
				}
			})
		})
	}
}

func TestPipelineAnAddedChannelItsPlatformRefusesStopsTheCore(t *testing.T) {
	t.Parallel()
	s := staged(t, []string{"one", "two"}, []string{"one", "two"}, []string{"one", "two"})
	s.channels["two"].Fail(errors.New("boom"))

	code := run(s.program, nil)

	if stderr := read(t, s.program.err.Name()); code != 1 || stderr != "duq: the channel two: boom\n" {
		t.Errorf("duq whose added channel two is refused exited with %d, stderr %q; want 1 and duq: the channel two: boom", code, stderr)
	}
	for name, ch := range s.channels {
		if got, want := ch.Calls(), []string{"check"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q, the core receiving from no channel", name, got, want)
		}
	}
}

func TestPipelineTheCoreRunsAChannelItWasGivenByTheRegistryAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := staged(t, []string{"one", "two"}, []string{"one", "two"}, []string{"one", "two"})
		stop := s.start(t)
		one, two := s.channels["one"], s.channels["two"]
		before, sent := len(one.Calls()), len(two.Calls())

		if err := two.Hand(channel.Inbound{ID: "7", Sender: "42", Address: "at-two", Text: "hello"}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		got := slices.DeleteFunc(two.Calls()[sent:], func(call string) bool { return !strings.HasPrefix(call, "send ") })
		if len(got) != 1 || !strings.HasPrefix(got[0], "send at-two: ") || len(one.Calls()) != before {
			t.Errorf("after hello in two, two was sent %q and one called %q; want one answer sent at at-two and nothing in one", got, one.Calls()[before:])
		}
		if err := stop(); err != nil {
			t.Errorf("the core ended with %v; want no error", err)
		}
	})
}
