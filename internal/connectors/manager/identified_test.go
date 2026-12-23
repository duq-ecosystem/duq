package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// onceRead is a store in memory that runs then once, after the first read of a connector.
type onceRead struct {
	*connectorstest.Store
	once *sync.Once
	then func()
}

func (s onceRead) Get(ctx context.Context, name string) (connectors.Connector, error) {
	c, err := s.Store.Get(ctx, name)
	s.once.Do(s.then)
	return c, err
}

// onceListed is a store in memory that runs then once, after the first list of the connectors.
type onceListed struct {
	*connectorstest.Store
	once *sync.Once
	then func()
}

func (s onceListed) List(ctx context.Context) ([]connectors.Listed, error) {
	list, err := s.Store.List(ctx)
	s.once.Do(s.then)
	return list, err
}

// once are servers that run then once, before the first opening of a session or the first sign-in.
type once struct {
	*connectorstest.Servers
	once *sync.Once
	then func()
}

func (o once) Open(ctx context.Context, s connectors.Server) (connectors.Session, connectors.Failure, error) {
	o.once.Do(o.then)
	return o.Servers.Open(ctx, s)
}

func (o once) SignIn(ctx context.Context, s connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	o.once.Do(o.then)
	return o.Servers.SignIn(ctx, s, fetch)
}

// srvAt returns the connector srv, titled Srv, at address, which declares the headers.
func srvAt(address string, headers ...connectors.Header) connectors.Connector {
	return connectors.Connector{Name: "srv", Title: "Srv", URL: address, Transport: connectors.StreamableHTTP, Headers: headers}
}

// replace removes the connector kept under the name of by from the store, the waits of its sign-in left as they are,
// and keeps by.
func (f *fixture) replace(t *testing.T, by connectors.Connector) {
	t.Helper()
	if err := f.store.Remove(t.Context(), f.kept(t, by.Name)); err != nil {
		t.Errorf("Remove(%q) = %v; want nil", by.Name, err)
	}
	f.add(t, by)
}

func TestPipelineAKeyGivenWhileItsConnectorIsRemovedIsNoKeyOfTheNext(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.waiting(t, "", token)
	removing := onceRead{f.store, &sync.Once{}, func() {
		if err := f.store.Remove(t.Context(), f.kept(t, "srv")); err != nil {
			t.Errorf("Remove(%q) = %v; want nil", "srv", err)
		}
	}}

	var mu sync.Mutex
	var written []string

	got, err := giveKey(t, f.built(t, removing, namedPut{Store: f.secrets, mu: &mu, names: &written}, 16384), "srv", "abc")
	f.waiting(t, "", token)
	next, nextErr := manager.ConnectText(t.Context(), f.manager, "srv")

	if err != nil || got != gone || len(written) != 0 {
		t.Errorf("Key(%q, %q) of a connector removed meanwhile = %q, %v, writing the secrets %q; want %q, nil, and no secret",
			"srv", "abc", got, err, written, gone)
	}
	if want := "Srv needs a key: The token. The owner sends: /key srv <key>"; nextErr != nil || next != want {
		t.Errorf("Connect(%q) of the next connector = %q, %v; want %q, nil", "srv", next, nextErr, want)
	}
}

func TestPipelineAKeyGivenWhileItsConnectorIsReplacedReachesNoServerOfTheOther(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://one.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.servers.Serve("https://two.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, srvAt("https://one.test/mcp", token))
	replacing := onceRead{f.store, &sync.Once{}, func() { f.replace(t, srvAt("https://two.test/mcp", token)) }}

	got, err := giveKey(t, f.built(t, replacing, f.secrets, 16384), "srv", "abc")

	if err != nil || got != gone {
		t.Errorf("Key(%q, %q) of a connector replaced meanwhile = %q, %v; want %q, nil", "srv", "abc", got, err, gone)
	}
	if list, err := manager.ListText(t.Context(), f.manager); err != nil || list != "srv — Srv, https://two.test/mcp, waits for a key" {
		t.Errorf("List() = %q, %v; want the kept connector to wait for a key, nil", list, err)
	}
	if asked := f.servers.Requests("https://two.test/mcp"); len(asked) != 0 {
		t.Errorf("the server of the other connector was asked %+v; want no request", asked)
	}
}

func TestPipelineASettingOfTheToolsThatEndsAfterItsConnectorWasReplacedLeavesTheOtherAsItIs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keepAs(t, srvAt("https://one.test/mcp"), connectors.Asks, "a")
	f.reach = once{f.servers, &sync.Once{}, func() { f.replace(t, srvAt("https://two.test/mcp")) }}

	got, err := manager.SetToolsText(t.Context(), f.built(t, f.store, f.secrets, 16384), "srv", nil, "free")

	if err != nil || got != gone {
		t.Errorf("SetTools(%q) of a connector replaced meanwhile = %q, %v; want %q, nil", "srv", got, err, gone)
	}
	if c, decisions := f.kept(t, "srv"), f.states(t, "srv"); c.URL != "https://two.test/mcp" || c.Connected || len(decisions) != 0 {
		t.Errorf("the connector kept under the name is %+v with the decisions %v; want the other one, not connected, with none", c, decisions)
	}
}

func TestPipelineACallWhoseConnectorWasReplacedCarriesNoKeyOfTheOther(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://two.test/mcp", connectorstest.Server{})
	f.keepAs(t, srvAt("https://one.test/mcp"), connectors.Free, "find")
	replacing := onceListed{f.store, &sync.Once{}, func() {
		f.replace(t, srvAt("https://two.test/mcp", token))
		if err := f.secrets.Put(t.Context(), f.key(t, "srv"), `{"Authorization":"Bearer other"}`); err != nil {
			t.Errorf("Put(%q) = %v; want nil", f.key(t, "srv"), err)
		}
	}}

	if got, err := provider(t, f.built(t, replacing, f.secrets, 16384)).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
		t.Errorf("Call(%q) = %+v, %v; want no error", "srv_find", got, err)
	}

	if asked := f.servers.Requests("https://two.test/mcp"); len(asked) != 0 {
		t.Errorf("the server of the other connector was asked %+v; want no request", asked)
	}
	for _, r := range f.servers.Requests("https://one.test/mcp") {
		if len(r.Server.Headers) != 0 {
			t.Errorf("the request to the first server carries the headers %v; want none of the other connector", r.Server.Headers)
		}
	}
}

func TestPipelineAConnectionThatEndsAfterAnotherAddressTookItsNameConnectsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://same.test/one", connectorstest.Server{Tools: definitions("first")})
	f.servers.Serve("https://same.test/two", connectorstest.Server{Tools: definitions("second")})
	var second string
	var secondErr error
	f.reach = once{f.servers, &sync.Once{}, func() { second, secondErr = manager.ConnectText(t.Context(), f.manager, "https://same.test/two") }}

	first, err := manager.ConnectText(t.Context(), f.built(t, f.store, f.secrets, 16384), "https://same.test/one")

	if want := "same.test is connected as same-test with 1 tool: second."; secondErr != nil || !strings.HasPrefix(second, want) {
		t.Errorf("the second Connect = %q, %v; want it to begin %q, nil", second, secondErr, want)
	}
	if want := "same-test is connected at another address: https://same.test/two."; err != nil || first != want {
		t.Errorf("the first Connect = %q, %v; want %q, nil", first, err, want)
	}
	if c := f.kept(t, "same-test"); c.URL != "https://same.test/two" || !c.Connected {
		t.Errorf("the connector %q is %+v; want it at %q, connected", "same-test", c, "https://same.test/two")
	}
}

func TestPipelineTwoConnectionsOfOneAddressBothConnectIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	var second string
	var secondErr error
	f.reach = once{f.servers, &sync.Once{}, func() { second, secondErr = manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp") }}

	first, err := manager.ConnectText(t.Context(), f.built(t, f.store, f.secrets, 16384), "https://srv.test/mcp")

	want := "srv.test is connected as srv-test with 1 tool: find.\nEvery tool asks the owner before it runs."
	if err != nil || secondErr != nil || first != want || second != want {
		t.Errorf("the two Connect = %q, %v and %q, %v; want %q, nil of both", first, err, second, secondErr, want)
	}
	list, err := f.store.List(t.Context())
	if err != nil || len(list) != 1 || !list[0].Connector.Connected || len(list[0].States) != 0 {
		t.Errorf("List() of the store = %+v, %v; want one connector, connected, with no decision, nil", list, err)
	}
}

func TestPipelineASignInThatEndsAfterItsConnectorWasReplacedKeepsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		var mu sync.Mutex
		var written []string
		m := f.built(t, f.store, namedPut{Store: f.secrets, mu: &mu, names: &written}, 16384)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}
		f.replace(t, connectors.Connector{Name: "srv-test", Title: "Other", URL: "https://two.test/mcp", Transport: connectors.StreamableHTTP})

		known := f.code()
		f.noNotice(t)

		if !known || len(written) != 0 {
			t.Errorf("Authorize(%q) = %t, and the sign-in wrote the secrets %q; want the wait left under way, and no secret", "1", known, written)
		}
		if c := f.kept(t, "srv-test"); c.Connected || c.SignIn != "" || len(f.states(t, "srv-test")) != 0 {
			t.Errorf("the kept connector is %+v with the tools %v; want it not connected, without a link and a tool", c, f.states(t, "srv-test"))
		}
		if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv-test")); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %v", f.oauth(t, "srv-test"), grant, err, secrets.ErrNotFound)
		}
	})
}

func TestPipelineASignInWhoseNameAnotherAddressTookGivesNoLink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		other := connectors.Connector{Name: "srv-test", Title: "Other", URL: "https://two.test/mcp", Transport: connectors.StreamableHTTP}
		taken := &sync.Once{}
		f.reach = signInAfter{f.servers, func() { taken.Do(func() { f.add(t, other) }) }}

		got, err := manager.ConnectText(t.Context(), f.built(t, f.store, f.secrets, 16384), signing)
		f.noNotice(t)

		if want := "srv-test is connected at another address: https://two.test/mcp."; err != nil || got != want {
			t.Errorf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, want)
		}
		if c := f.kept(t, "srv-test"); c.URL != other.URL || c.SignIn != "" {
			t.Errorf("the kept connector is %+v; want the other one, without a link", c)
		}
		if f.code() {
			t.Errorf("Authorize(%q) = true; want the wait at the return ended", "1")
		}
	})
}

// signInAfter are servers that run then before every sign-in.
type signInAfter struct {
	*connectorstest.Servers
	then func()
}

func (s signInAfter) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	s.then()
	return s.Servers.SignIn(ctx, srv, fetch)
}

func TestPipelineASignInWhoseConnectorWasRemovedBeforeItsLinkAnswersItsRequest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.add(t, connectors.Connector{Name: "srv-test", Title: "srv.test", URL: signing, Transport: connectors.StreamableHTTP})
		f.reach = once{f.servers, &sync.Once{}, func() {
			if err := f.store.Remove(t.Context(), f.kept(t, "srv-test")); err != nil {
				t.Errorf("Remove(%q) = %v; want nil", "srv-test", err)
			}
		}}

		got, err := manager.ConnectText(t.Context(), f.built(t, f.store, f.secrets, 16384), "srv-test")
		f.noNotice(t)

		if want := "No MCP server is connected as srv-test."; err != nil || got != want {
			t.Errorf("Connect(%q) of a connector removed meanwhile = %q, %v; want %q, nil", "srv-test", got, err, want)
		}
		if c, err := f.store.Get(t.Context(), "srv-test"); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("Get(%q) = %+v, %v; want %v", "srv-test", c, err, connectors.ErrNotFound)
		}
	})
}

func TestPipelineARenewalWithNoGrantKeptIsNotFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"token":"t1"}`)
	if got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("Call(%q, {}) = %+v, %v; want no error", "srv_find", got, err)
	}
	if err := f.secrets.Delete(t.Context(), f.oauth(t, "srv")); err != nil {
		t.Fatalf("Delete(%q) = %v; want nil", f.oauth(t, "srv"), err)
	}

	for name, grants := range map[string]connectors.Grants{
		"the manager's": f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants, "the double's": &connectorstest.Grants{},
	} {
		called := false
		err := grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
			called = true
			return kept, nil
		})
		if !errors.Is(err, connectors.ErrSignedOut) || called {
			t.Errorf("Renew() of %s grants with none kept = %v, calling the function: %t; want %v, without a call", name, err, called, connectors.ErrSignedOut)
		}
	}
}
