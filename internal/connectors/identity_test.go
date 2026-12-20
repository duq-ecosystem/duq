package connectors_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// swapping is a store that, once armed, takes its connector of the name of next away after the read at, as the
// owner removed it, and keeps next in its place with the secret given, as the owner connected another server under
// the name: what read the connector before still holds the one taken away.
type swapping struct {
	*connectorstest.Store
	f             *fixture
	at            string
	next          connectors.Connector
	secret, value string
	armed         atomic.Bool
}

// swapped returns a store over the store of f that swaps the connector of the name of next at the read at, once
// armed, keeping value as the secret named by secret of next, when secret is not nil; f's manager uses it.
func (f *fixture) swapped(t *testing.T, at string, next connectors.Connector, secret func(connectors.Connector) string, value string) *swapping {
	t.Helper()
	s := &swapping{Store: f.store, f: f, at: at, next: next, value: value}
	if secret != nil {
		s.secret = secret(next)
	}
	f.manager = f.over(t, s)
	return s
}

// swap swaps the connector after the read at of the connector name, once armed.
func (s *swapping) swap(ctx context.Context, at, name string) {
	if at != s.at || name != s.next.Name || !s.armed.CompareAndSwap(true, false) {
		return
	}
	err := errors.Join(s.Remove(ctx, name), s.Add(ctx, s.next))
	if s.secret != "" {
		err = errors.Join(err, s.f.secrets.Put(ctx, s.secret, s.value))
	}
	if err != nil {
		panic(err)
	}
}

func (s *swapping) Get(ctx context.Context, name string) (connectors.Connector, error) {
	c, err := s.Store.Get(ctx, name)
	s.swap(ctx, "Get", name)
	return c, err
}

func (s *swapping) Tools(ctx context.Context, name string) ([]connectors.Tool, error) {
	kept, err := s.Store.Tools(ctx, name)
	s.swap(ctx, "Tools", name)
	return kept, err
}

// other is the connector the owner keeps under the name after removing the connector of that name.
func other(name, address string) connectors.Connector {
	return connectors.Connector{ID: "other", Name: name, Title: "Other", URL: address, Transport: "streamable-http"}
}

// headersTo returns the values of the header of the requests to host.
func (f *fixture) headersTo(host, header string) []string {
	var out []string
	for _, r := range f.hosts.requests(host) {
		out = append(out, r.Header.Get(header))
	}
	return out
}

func TestARenewalRenewsOnlyTheConnectorItStartedFor(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2"})
	f.protect(t, "srv.test", []string{"t2", "tB"}, sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "srv", "t1", "2000-01-01T00:00:00Z")
	b := other("srv", "https://other.test/mcp")
	s := f.swapped(t, "Get", b, connectors.GrantName, `{"address":"https://other.test/mcp","client_id":"`+publicURL+
		`/oauth/client.json","token_url":"https://`+authHost+`/token","token":{"access_token":"tB","token_type":"Bearer",`+
		`"refresh_token":"rB","expiry":"`+never+`"}}`)
	s.armed.Store(true)

	if _, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}

	if bearers := f.bearers("srv.test"); slices.Contains(bearers, "Bearer tB") {
		t.Fatalf("the requests to srv.test had the Authorization %q, want none of the other connector's token", bearers)
	}
}

func TestACallSendsTheKeysOfItsConnectorOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	if err := f.secrets.Put(t.Context(), "connector/srv", `{"X-Key":"kA"}`); err != nil {
		t.Fatal(err)
	}
	s := f.swapped(t, "Tools", other("srv", "https://other.test/mcp"), connectors.KeyName, `{"X-Key":"kB"}`)
	s.armed.Store(true)

	if _, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}

	if keys := f.headersTo("srv.test", "X-Key"); slices.Contains(keys, "kB") {
		t.Fatalf("the requests to srv.test had the X-Key %q, want none of the other connector's key", keys)
	}
}

func TestASignInEndsForTheConnectorItStartedFor(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		b := other("srv-test", "https://srv.test/mcp")
		s := f.swapped(t, "Get", b, nil, "")
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
		s.armed.Store(true)

		f.callback(url.Values{"state": {state}, "code": {"code"}})
		<-f.told

		if _, err := f.secrets.Get(t.Context(), connectors.GrantName(b)); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the connector kept in place of the one signing in has a sign-in (%v), want none", err)
		}
		if kept, err := f.store.Tools(t.Context(), "srv-test"); err != nil || len(kept) != 0 {
			t.Fatalf("the connector kept in place of the one signing in has the tools %v, %v; want none", kept, err)
		}
	})
}

func TestAnApprovedCallRunsOnlyForTheConnectorItWasApprovedFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ tool, arguments, want string }{
		"a tool of the server": {"srv_find", `{}`, "srv_find is not a tool of Duq any more."},
		"a removal":            {"connectors_remove", `{"connector":"srv"}`, "No MCP server is connected as srv."},
		"a setting of tools":   {"connectors_set_tools", `{"connector":"srv","state":"free"}`, "No MCP server is connected as srv."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.serve("srv.test", sdkTool("find", "Finds"))
			f.serve("other.test", sdkTool("find", "Finds"))
			f.keep(t, "srv", connectors.Asks, "find")
			p := connectors.NewProvider(f.manager)
			_, recorded := offer(t, p, c.tool, c.arguments)
			if len(recorded) != 1 {
				t.Fatalf("the call of %s waits for %d confirmations, want one", c.tool, len(recorded))
			}
			if err := errors.Join(f.store.Remove(t.Context(), "srv"), f.store.Add(t.Context(), other("srv", "https://other.test/mcp")),
				f.store.SetTools(t.Context(), "srv", []connectors.Tool{{Name: "find", InputSchema: json.RawMessage(`{"type":"object"}`), State: connectors.Asks}})); err != nil {
				t.Fatal(err)
			}

			got, err := approval.NewGate(p).ExecuteApproved(t.Context(), recorded[0])

			if err != nil || !got.IsError || got.Content != c.want {
				t.Fatalf("the approved call returned %+v, %v; want the error result %q", got, err, c.want)
			}
			if asked := f.hosts.requests("other.test"); len(asked) != 0 {
				t.Fatalf("other.test was sent %d requests, want none", len(asked))
			}
			if states := f.states(t, "srv"); states["find"] != connectors.Asks {
				t.Fatalf("the other connector's tools are %v, want find asks", states)
			}
		})
	}
}
