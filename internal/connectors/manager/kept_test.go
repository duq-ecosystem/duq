package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// connected is the notice of the connection of srv.test with its tool find.
const connected = `"srv.test" is connected as "srv-test" with 1 tool: "find".` + "\nEvery tool asks the owner before it runs."

// kept returns the connector name as the store keeps it.
func (f *fixture) kept(t *testing.T, name string) connectors.Connector {
	t.Helper()
	c, err := f.store.Get(t.Context(), name)
	if err != nil {
		t.Fatalf("Get(%q) = %v; want the connector kept", name, err)
	}
	return c
}

func TestPipelineASignInThatBeganIsKeptWhenItsLinkIsGiven(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		held := heldReturn{Return: f.ret, answer: make(chan struct{}), state: make(chan string, 1)}
		m := manager.New(manager.Dependencies{
			Store: f.store, ToolStore: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns,
			Return: held, Notify: func(_ context.Context, text string) { f.notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Tools: 200, Text: 16384})
		linked := make(chan string)
		go func() {
			got, err := m.Connect(t.Context(), signing)
			linked <- fmt.Sprint(got, err)
		}()
		<-held.state
		synctest.Wait()
		if c, err := f.store.Get(t.Context(), "srv-test"); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("Get(%q) before the hub held the wait = %+v, %v; want %v", "srv-test", c, err, connectors.ErrNotFound)
		}

		close(held.answer)

		if got, want := <-linked, asking+"<nil>"; got != want {
			t.Errorf("Connect(%q) = %q; want %q", signing, got, want)
		}
		if c := f.kept(t, "srv-test"); c.Connected || c.SignIn == "" {
			t.Errorf("Get(%q) once the link is given = %+v; want it not connected, its sign-in begun", "srv-test", c)
		}
		f.code()
		f.endOfASignIn()
	})
}

// brokenWrites is the store of connectors in memory that keeps neither a connector nor that a sign-in began.
type brokenWrites struct {
	*connectorstest.Store
}

func (brokenWrites) Add(context.Context, connectors.Connector) (connectors.Connector, error) {
	return connectors.Connector{}, errBroken
}

func (brokenWrites) SetSignIn(context.Context, connectors.Connector, string) (string, error) {
	return "", errBroken
}

func TestPipelineAStoreThatCannotKeepThatASignInBeganGivesNoLink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()

		got, err := f.built(t, brokenWrites{Store: f.store}, f.secrets, 200, 16384).Connect(t.Context(), signing)

		if !errors.Is(err, errBroken) || got != "" {
			t.Errorf("Connect(%q) over a store that keeps nothing = %q, %v; want no text and %v", signing, got, err, errBroken)
		}
		f.noNotice(t)
		if c, err := f.store.Get(t.Context(), "srv-test"); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("Get(%q) = %+v, %v; want %v", "srv-test", c, err, connectors.ErrNotFound)
		}
		if f.code() {
			t.Errorf("Authorize(%q) after the store failed = true; want its wait ended", "1")
		}
	})
}

func TestPipelineASignInThatConnectedTheServerIsEndedWithItsTools(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := f.manager.Connect(t.Context(), signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()
		f.endOfASignIn()

		if c := f.kept(t, "srv-test"); !c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) after the sign-in = %+v; want it connected, its sign-in not begun", "srv-test", c)
		}
		if got, want := f.states(t, "srv-test"), map[string]connectors.State{"find": connectors.Asks}; !reflect.DeepEqual(got, want) {
			t.Errorf("the states of the tools of srv-test are %v; want %v", got, want)
		}
	})
}

func TestPipelineASignInThatFailedAfterItsLinkIsEndedAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := f.manager.Connect(t.Context(), signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.ret.Refuse("1", "access_denied", "")
		f.endOfASignIn()

		if c := f.kept(t, "srv-test"); c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) after the refusal = %+v; want it not connected, its sign-in not begun", "srv-test", c)
		}
		if got := f.states(t, "srv-test"); len(got) != 0 {
			t.Errorf("the tools of srv-test are %v; want none", got)
		}
	})
}

func TestPipelineASignInAgainIsKeptOnTheConnectedConnector(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"code":"old"}`)

		if got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil || !got.IsError {
			t.Fatalf("Call(%q, {}) = %+v, %v; want the error result of a sign-in again, nil", "srv_find", got, err)
		}

		if c := f.kept(t, "srv"); !c.Connected || c.SignIn == "" {
			t.Errorf("Get(%q) once the link is given = %+v; want it connected, its sign-in begun", "srv", c)
		}
		if got, want := f.states(t, "srv"), map[string]connectors.State{"find": connectors.Free}; !reflect.DeepEqual(got, want) {
			t.Errorf("the states of the tools of srv are %v; want %v", got, want)
		}
		f.code()
		f.endOfASignIn()
		if c := f.kept(t, "srv"); !c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) after the sign-in = %+v; want it connected, its sign-in not begun", "srv", c)
		}
	})
}

func TestPipelineASignInThatSucceededAsTheCoreStoppedIsKeptAndTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		release := make(chan struct{})
		f.reach = lingering{Servers: f.servers, release: release}
		m := f.built(t, f.store, f.secrets, 200, 16384)
		if got, err := m.Connect(t.Context(), signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()
		synctest.Wait()
		f.stop()
		synctest.Wait()
		close(release)

		if told := <-f.notices; told != connected {
			t.Errorf("the notice was %q; want %q", told, connected)
		}
		if c := f.kept(t, "srv-test"); !c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) = %+v; want it connected, its sign-in not begun", "srv-test", c)
		}
	})
}

func TestPipelineASignInLeftBegunIsEndedAndToldWhenTheCoreStarts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP})
	f.add(t, connectors.Connector{Name: "key", Title: "Key", URL: "https://key.test/mcp", Transport: connectors.StreamableHTTP})
	f.keep(t, "old", connectors.Free, "find")
	for _, name := range []string{"srv", "old"} {
		if _, err := f.store.SetSignIn(t.Context(), f.kept(t, name), "https://as.test/authorize"); err != nil {
			t.Fatalf("SetSignIn(%q) = %v; want nil", name, err)
		}
	}
	var told []string
	m := manager.New(manager.Dependencies{
		Store: f.store, ToolStore: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns,
		Return: f.ret, Notify: func(_ context.Context, text string) { told = append(told, text) },
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Tools: 200, Text: 16384})

	err := m.Start(t.Context())

	const stopped = " was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good."
	if want := []string{`"Title of old"` + stopped, `"Srv"` + stopped}; err != nil || !reflect.DeepEqual(told, want) {
		t.Errorf("Start() = %v with the notices %q; want nil with %q", err, told, want)
	}
	if srv, old := f.kept(t, "srv"), f.kept(t, "old"); srv.Connected || srv.SignIn != "" || !old.Connected || old.SignIn != "" {
		t.Errorf("after the start the store holds %+v and %+v; want srv not connected, old connected, the sign-in of neither begun", srv, old)
	}
	if got, want := f.states(t, "old"), map[string]connectors.State{"find": connectors.Free}; !reflect.DeepEqual(got, want) {
		t.Errorf("the states of the tools of old are %v; want %v", got, want)
	}
	if err := m.Start(t.Context()); err != nil || len(told) != 2 {
		t.Errorf("a second Start() = %v with the notices %q; want nil and no notice more", err, told)
	}
}

func TestPipelineTheCoresStopLeavesASignInBegunAndTellsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := f.manager.Connect(t.Context(), signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.stop()

		f.noNotice(t)
		if f.code() {
			t.Errorf("Authorize(%q) after the core stopped = true; want its wait ended", "1")
		}
		if c := f.kept(t, "srv-test"); c.Connected || c.SignIn == "" {
			t.Errorf("Get(%q) after the core stopped = %+v; want it not connected, its sign-in begun", "srv-test", c)
		}
	})
}

// countedWrites is the store of connectors in memory that counts what it was asked to add and to remove.
type countedWrites struct {
	*connectorstest.Store
	writes *atomic.Int32
}

func (s countedWrites) Add(ctx context.Context, c connectors.Connector) (connectors.Connector, error) {
	s.writes.Add(1)
	return s.Store.Add(ctx, c)
}

func (s countedWrites) Remove(ctx context.Context, c connectors.Connector) error {
	s.writes.Add(1)
	return s.Store.Remove(ctx, c)
}

// countedDeletes is the store of secrets in memory that counts what it was asked to delete.
type countedDeletes struct {
	*secretstest.Memory
	deletes *atomic.Int32
}

func (s countedDeletes) Delete(ctx context.Context, name secrets.Name) error {
	s.deletes.Add(1)
	return s.Memory.Delete(ctx, name)
}

func TestPipelineANewServerThatFailsWasNeverKept(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://fails.test/mcp", connectorstest.Server{Failure: failing("boom")})
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})
		writes, deletes := &atomic.Int32{}, &atomic.Int32{}
		m := f.built(t, countedWrites{Store: f.store, writes: writes}, countedDeletes{Memory: f.secrets, deletes: deletes}, 200, 16384)

		failed, err := m.Connect(t.Context(), "https://fails.test/mcp")
		if want := "fails.test did not connect: "; err != nil || !strings.HasPrefix(failed, want) {
			t.Errorf("Connect(%q) = %q, %v; want a text that begins with %q, nil", "https://fails.test/mcp", failed, err, want)
		}
		refused, err := m.Connect(t.Context(), signing)
		if want := "srv.test did not sign in: "; err != nil || !strings.HasPrefix(refused, want) {
			t.Errorf("Connect(%q) = %q, %v; want a text that begins with %q, nil", signing, refused, err, want)
		}

		if writes.Load() != 0 || deletes.Load() != 0 {
			t.Errorf("the store of connectors was asked %d additions and removals, and the store of secrets %d deletions; want none",
				writes.Load(), deletes.Load())
		}
	})
}

func TestPipelineANewServerIsKeptAfterItAnswered(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.reach = meanwhile{f.servers, func() {
		if c, err := f.store.Get(t.Context(), "srv-test"); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("Get(%q) while the server is asked = %+v, %v; want %v", "srv-test", c, err, connectors.ErrNotFound)
		}
	}}

	if got, err := f.built(t, f.store, f.secrets, 200, 16384).Connect(t.Context(), "https://srv.test/mcp"); err != nil {
		t.Fatalf("Connect(%q) = %q, %v; want no error", "https://srv.test/mcp", got, err)
	}

	if c := f.kept(t, "srv-test"); !c.Connected {
		t.Errorf("Get(%q) after the connection = %+v; want it connected", "srv-test", c)
	}
	if got, want := f.states(t, "srv-test"), map[string]connectors.State{"find": connectors.Asks}; !reflect.DeepEqual(got, want) {
		t.Errorf("the states of the tools of srv-test are %v; want %v", got, want)
	}
}
