package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// signing is the server at https://srv.test/mcp that asks for a sign-in and lists the tool find, and asking the text
// of its first sign-in.
const (
	signing = "https://srv.test/mcp"
	asking  = "srv.test asks for a sign-in. The owner opens: " + signing + "/authorize?state=1"
)

// signingServer has srv.test answer as the server that asks for a sign-in.
func (f *fixture) signingServer() {
	f.servers.Serve(signing, connectorstest.Server{Tools: definitions("find"), Err: connectors.ErrUnauthorized})
}

// code gives the sign-in of the state the code "code" as the callback does, and reports whether the state was known.
func (f *fixture) code(state string) bool {
	return f.signIns.Authorize(state, connectors.Authorization{Code: "code", State: state})
}

// endOfASignIn waits for what the sign-in under way tells the owner, so that the bubble of the test ends.
func (f *fixture) endOfASignIn() {
	<-f.told
}

func TestTheCallbackFinishesTheConnection(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got := must(t)(f.manager.Connect(t.Context(), signing)); got != asking {
			t.Fatalf("Connect returned %q, want %q", got, asking)
		}

		if !f.code("1") {
			t.Fatal("the state of the link is not known")
		}

		if told, want := <-f.told, "srv.test is connected as srv-test with 1 tools: find.\nEvery tool asks the owner before it runs."; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
		if states := f.states(t, "srv-test"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Asks}) {
			t.Fatalf("the connector has the tools %v, want find asking", states)
		}
		if grant, err := f.secrets.Get(t.Context(), "oauth/srv-test"); err != nil || grant != `{"code":"code"}` {
			t.Fatalf("the secret oauth/srv-test is %q, %v; want the grant of the sign-in", grant, err)
		}
	})
}

func TestASecondRequestGetsTheSameLink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		first := must(t)(f.manager.Connect(t.Context(), signing))

		second := must(t)(f.manager.Connect(t.Context(), signing))

		signIns := 0
		for _, r := range f.servers.Requests(signing) {
			if r.Server.OAuth != nil {
				signIns++
			}
		}
		if first != asking || second != first || signIns != 1 {
			t.Fatalf("the requests were answered %q and %q after %d sign-ins; want %q twice after one", first, second, signIns, asking)
		}
		f.endOfASignIn()
	})
}

func TestAStateIsKnownOnceAndOnlyWhileItsSignInIsUnderWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		must(t)(f.manager.Connect(t.Context(), signing))

		unknown, first, second := f.code("unknown"), f.code("1"), f.code("1")

		if unknown || !first || second {
			t.Fatalf("the states unknown, known and known again were known: %v, %v, %v; want false, true, false", unknown, first, second)
		}
		f.endOfASignIn()
	})
}

func TestARefusalOfTheServiceIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		must(t)(f.manager.Connect(t.Context(), signing))

		reason, known := f.signIns.Refuse("1", "access_denied")

		if !known || reason != "the service refused: access_denied" {
			t.Fatalf("Refuse returned %q, %v; want the refusal and the state known", reason, known)
		}
		if told, want := <-f.told, "srv.test did not sign in: the service refused: access_denied"; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
	})
}

// countedRemove is the store of connectors in memory that counts its removals.
type countedRemove struct {
	*connectorstest.Store
	removals *atomic.Int32
}

func (s countedRemove) Remove(ctx context.Context, name string) error {
	s.removals.Add(1)
	return s.Store.Remove(ctx, name)
}

func TestPipelineARemovedConnectorEndsItsSignInSilentlyAndKeepsNoToken(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		removals := &atomic.Int32{}
		m := f.built(t, countedRemove{Store: f.store, removals: removals}, f.secrets, 200, 16384)
		must(t)(m.Connect(t.Context(), signing))

		got := must(t)(m.Remove(t.Context(), "srv-test"))
		known := f.code("1")
		synctest.Wait()

		if got != "srv.test is removed." || known {
			t.Fatalf("Remove returned %q and the state of its link was known: %v; want it removed and the state unknown", got, known)
		}
		select {
		case told := <-f.told:
			t.Fatalf("the owner was told %q, want nothing", told)
		default:
		}
		if _, err := f.secrets.Get(t.Context(), "oauth/srv-test"); !errors.Is(err, secrets.ErrNotFound) || removals.Load() != 1 {
			t.Fatalf("the secret oauth/srv-test is kept (%v) after %d removals, want none after one", err, removals.Load())
		}
	})
}

func TestASignInEndsSilentlyWhenTheCoreStops(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		must(t)(f.manager.Connect(t.Context(), signing))

		f.stop()
		synctest.Wait()

		select {
		case told := <-f.told:
			t.Fatalf("the owner was told %q, want nothing", told)
		default:
		}
		if f.code("1") {
			t.Fatal("the state of the link is known after the core stopped, want it unknown")
		}
	})
}

// grant keeps the sign-in g of the connector srv.
func (f *fixture) grant(t *testing.T, g string) {
	t.Helper()
	if err := f.secrets.Put(t.Context(), "oauth/srv", g); err != nil {
		t.Fatal(err)
	}
}

func TestTheKeptSignInGoesWithEveryCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"code":"kept"}`)

	_, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	asked := f.servers.Requests("https://srv.test/mcp")
	if err != nil || len(asked) != 1 || asked[0].Server.OAuth == nil || string(asked[0].Server.OAuth.Grant) != `{"code":"kept"}` ||
		asked[0].Server.OAuth.Client.ClientID != publicURL+"/oauth/client.json" {
		t.Fatalf("Call returned %v and the server was asked %+v, want one call with the kept sign-in", err, asked)
	}
}

// countedPut is the store of secrets in memory that counts its writes.
type countedPut struct {
	*secretstest.Memory
	puts *atomic.Int32
}

func (s countedPut) Put(ctx context.Context, name, value string) error {
	s.puts.Add(1)
	return s.Memory.Put(ctx, name, value)
}

func TestPipelineARenewalIsGivenTheGrantKeptLastAndKeepsWhatItReturns(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"token":"t1"}`)
	puts := &atomic.Int32{}
	m := f.built(t, f.store, countedPut{Memory: f.secrets, puts: puts}, 200, 16384)
	if _, err := manager.NewProvider(m).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	grants := f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants
	var given []string
	for range 2 {
		if err := grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
			given = append(given, string(kept))
			return json.RawMessage(`{"token":"t2"}`), nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	kept, err := f.secrets.Get(t.Context(), "oauth/srv")

	if want := []string{`{"token":"t1"}`, `{"token":"t2"}`}; err != nil || kept != `{"token":"t2"}` || !reflect.DeepEqual(given, want) {
		t.Fatalf("the renewals were given %q and the grant kept is %s, %v; want %q and the grant of t2", given, kept, err, want)
	}
	if puts.Load() != 1 {
		t.Fatalf("the renewals wrote %d times, want once: the second returned the grant kept", puts.Load())
	}
}

func TestPipelineTwoRenewalsOfOneServerRunOneAtATime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"token":"t1"}`)
		if _, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
		grants := f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants
		given, ended, release := make(chan string, 2), make(chan error, 2), make(chan struct{})

		go func() {
			ended <- grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
				given <- string(kept)
				<-release
				return json.RawMessage(`{"token":"t2"}`), nil
			})
		}()
		synctest.Wait()
		go func() {
			ended <- grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
				given <- string(kept)
				return kept, nil
			})
		}()
		synctest.Wait()
		close(release)

		first, second := <-given, <-given
		if err := errors.Join(<-ended, <-ended); err != nil {
			t.Fatal(err)
		}
		if first != `{"token":"t1"}` || second != `{"token":"t2"}` {
			t.Fatalf("the renewals were given %s and %s, want t1, then what the first kept, t2", first, second)
		}
	})
}

func TestPipelineACallOfAServerThatSignedDuqOutGivesALink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"code":"old"}`)

		got, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

		want := "Title of srv asks for a sign-in again. The owner opens: " + signing + "/authorize?state=1"
		if err != nil || got.Content != want || !got.IsError {
			t.Fatalf("Call returned %+v, %v; want the error %q", got, err, want)
		}
		f.code("1")
		if told := <-f.told; told != "Title of srv is signed in." {
			t.Fatalf("the owner was told %q, want that the server is signed in", told)
		}
		if states := f.states(t, "srv"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Free}) {
			t.Fatalf("after the sign-in the connector has the tools %v, want find free", states)
		}
		if grant, err := f.secrets.Get(t.Context(), "oauth/srv"); err != nil || grant != `{"code":"code"}` {
			t.Fatalf("the secret oauth/srv is %q, %v; want the new grant", grant, err)
		}
	})
}

func TestASignInNobodyFinishedIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		must(t)(f.manager.Connect(t.Context(), signing))
		start := time.Now()

		told := <-f.told

		if want := "srv.test was not signed in to: the link is no longer good. Ask Duq to connect it again."; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
		if waited := time.Since(start); waited != signInTimeout {
			t.Fatalf("the owner was told after %v, want %v", waited, signInTimeout)
		}
		if got, want := must(t)(f.manager.List(t.Context())), "srv-test — srv.test, https://srv.test/mcp, waits for a sign-in"; got != want {
			t.Fatalf("List returned %q, want %q", got, want)
		}
	})
}

func TestAServerThatStallsItsSignInIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Err: connectors.ErrUnauthorized, Stalls: true})
		start := time.Now()

		got := must(t)(f.manager.Connect(t.Context(), signing))

		if want := "srv.test did not sign in: its sign-in did not start in time"; got != want || time.Since(start) != timeout {
			t.Fatalf("Connect returned %q after %v, want %q after %v", got, time.Since(start), want, timeout)
		}
		f.expectNoConnectors(t)
	})
}
