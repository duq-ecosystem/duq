package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"google.golang.org/grpc"
	grpchealth "google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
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
	// channels are the channels in memory by name, which the adapters build.
	channels map[string]*channeltest.Channel
	adapters map[string]channeladapter.Adapter
	ids      identity.Identity
	store    *secretstest.Memory
	journal  journal.Journal
	mu       sync.Mutex
	built    []string
}

// staged returns the core whose registry holds the channels in memory of the names, with a kept credential of each
// name of credentials and an owner who has the account 42, at the address at-<name>, in each name of accounts.
func staged(t *testing.T, names, credentials, accounts []string) *stage {
	t.Helper()
	s := &stage{
		channels: map[string]*channeltest.Channel{}, adapters: map[string]channeladapter.Adapter{},
		ids: identitytest.New(), store: secretstest.New(), journal: journaltest.New(),
	}
	for _, name := range accounts {
		if err := s.ids.PairOwner(t.Context(), identity.Account{Channel: name, ExternalID: "42", Address: "at-" + name}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range credentials {
		s.keep(t, name)
	}
	for _, name := range names {
		s.channels[name] = channeltest.New(name)
		s.adapters[name] = channeladapter.Adapter{New: func(func(string) (string, bool), string, *slog.Logger) (channeladapter.Checked, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.built = append(s.built, name)
			return s.channels[name], nil
		}}
	}
	s.program = s.core(t)
	return s
}

// keep keeps a credential of the channel name in the store of the core.
func (s *stage) keep(t *testing.T, name string) {
	t.Helper()
	if err := s.store.Put(t.Context(), secrets.Channel(name), "credential"); err != nil {
		t.Fatal(err)
	}
}

// core returns a program of the core on the registry, the identity, the store and the journal of the stage, with
// listeners of its own that stay open.
func (s *stage) core(t *testing.T) program {
	t.Helper()
	open := serving(t).open
	open.channels = func(http.RoundTripper) map[string]channeladapter.Adapter { return s.adapters }
	served := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := served(ctx, dsn, key)
		db.identity, db.secrets, db.journal = s.ids, s.store, s.journal
		return db, err
	}
	return coreProgram(t, open, "", "rev", with(coreEnvironment(t), "DUQ_DEFAULT_CHANNEL", "one"))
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

// answering is the engine that answers every step with one text.
type answering string

func (a answering) Step(context.Context, engine.Request) (engine.Reply, error) {
	return engine.Reply{Message: engine.Message(false, "", string(a))}, nil
}

func (answering) Close() error { return nil }

func TestPipelineTheCoreRunsAChannelItWasGivenByTheRegistryAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := staged(t, []string{"one", "two"}, []string{"one", "two"}, []string{"one", "two"})
		lis := bufconn.Listen(1 << 20)
		srv := grpc.NewServer()
		grpc_health_v1.RegisterHealthServer(srv, grpchealth.NewServer())
		enginev2.RegisterEngineServiceServer(srv, remote.NewServer(answering("ok")))
		go func() { _ = srv.Serve(lis) }() //nolint:errcheck // the test ends the server it started.
		t.Cleanup(srv.Stop)
		s.program.open.serviceDial = func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }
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

func TestPipelineTheChannelsOfAStartFollowFromTheStoreAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := staged(t, []string{"one", "two"}, []string{"one"}, []string{"one", "two"})
		if err := s.start(t)(); err != nil {
			t.Fatalf("the first core ended with %v; want no error", err)
		}
		first := s.names()
		s.keep(t, "two")
		s.program = s.core(t)

		if err := s.start(t)(); err != nil {
			t.Fatalf("the second core ended with %v; want no error", err)
		}

		if second := s.names()[len(first):]; !slices.Equal(first, []string{"one"}) || !slices.Equal(second, []string{"one", "two"}) {
			t.Errorf("the first core built %q and the second %q; want one alone, and then one and two", first, second)
		}
	})
}
