package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// meanwhile are servers in memory that run removal before they answer a request but a sign-in.
type meanwhile struct {
	*connectorstest.Servers
	removal func()
}

func (m meanwhile) Tools(ctx context.Context, s connectors.Server, limit int) (connectors.Listing, connectors.Failure, error) {
	m.removal()
	return m.Servers.Tools(ctx, s, limit)
}

func (m meanwhile) Call(ctx context.Context, s connectors.Server, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	m.removal()
	return m.Servers.Call(ctx, s, tool, arguments)
}

// removedOnceListed is a store in memory that counts the lists and the tools it is asked for, and removes the
// connector name once the connectors were listed.
type removedOnceListed struct {
	*connectorstest.Store
	name         string
	lists, tools *atomic.Int32
}

func (s removedOnceListed) List(ctx context.Context) ([]connectors.Listed, error) {
	s.lists.Add(1)
	list, err := s.Store.List(ctx)
	return list, errors.Join(err, removed(ctx, s.Store, s.name))
}

func (s removedOnceListed) Tools(ctx context.Context, c connectors.Connector) ([]connectors.Tool, error) {
	s.tools.Add(1)
	return s.Store.Tools(ctx, c)
}

// removed removes the connector kept under name, when there is one, from s.
func removed(ctx context.Context, s *connectorstest.Store, name string) error {
	c, err := s.Get(ctx, name)
	if errors.Is(err, connectors.ErrNotFound) {
		return nil
	}
	return errors.Join(err, s.Remove(ctx, c))
}

// removedOnceRead is a store in memory that removes a connector once it was read.
type removedOnceRead struct{ *connectorstest.Store }

func (s removedOnceRead) Get(ctx context.Context, name string) (connectors.Connector, error) {
	c, err := s.Store.Get(ctx, name)
	return c, errors.Join(err, s.Remove(ctx, c))
}

// gone is the answer about the connector srv that is not kept.
const gone = "No MCP server is connected as srv."

func TestPipelineAConnectorRemovedDuringARequestIsToldAsNotConnected(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		connected bool
	}{{"refresh", true}, {"connection", false}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
			f.reach = meanwhile{f.servers, func() {
				if got, err := f.manager.Remove(t.Context(), "srv"); err != nil {
					t.Errorf("Remove(%q) = %q, %v; want no error", "srv", got, err)
				}
			}}
			m := f.built(t, f.store, f.secrets, 200, 16384)
			action := m.Connect
			if c.connected {
				f.keep(t, "srv", connectors.Free, "find")
				action = m.Refresh
			} else {
				f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP})
			}

			got, err := action(t.Context(), "srv")

			if err != nil || got != gone {
				t.Errorf("the %s of %q = %q, %v; want %q, nil", c.name, "srv", got, err, gone)
			}
			if kept, err := f.store.Get(t.Context(), "srv"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Get(%q) = %+v, %v; want %v", "srv", kept, err, connectors.ErrNotFound)
			}
		})
	}
}

func TestPipelineTheConnectorsAndTheirToolsAreListedByOneRead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "one", connectors.Free, "find")
	f.keep(t, "two", connectors.Free, "find")
	lists, tools := &atomic.Int32{}, &atomic.Int32{}

	got, err := f.built(t, removedOnceListed{f.store, "one", lists, tools}, f.secrets, 200, 16384).List(t.Context())

	want := "one — Title of one, https://one.test/mcp\n  find: free\ntwo — Title of two, https://two.test/mcp\n  find: free"
	if err != nil || got != want || lists.Load() != 1 || tools.Load() != 0 {
		t.Errorf("List() = %q, %v, after %d lists and %d reads of tools; want %q, nil, after one list and no read of tools",
			got, err, lists.Load(), tools.Load(), want)
	}

	f.keep(t, "one", connectors.Free, "find")
	lists.Store(0)
	listed, err := provider(t, f.built(t, removedOnceListed{f.store, "one", lists, tools}, f.secrets, 200, 16384)).List(t.Context())

	var deferred []string
	for _, tool := range listed {
		if tool.Deferred {
			deferred = append(deferred, tool.Name)
		}
	}
	if names := strings.Join(deferred, " "); err != nil || names != "one_find two_find" || lists.Load() != 1 || tools.Load() != 0 {
		t.Errorf("List() of the tools gives the servers' tools %q, %v, after %d lists and %d reads of tools; want %q, nil, after one list and no read of tools",
			names, err, lists.Load(), tools.Load(), "one_find two_find")
	}
}

func TestPipelineAConnectorRemovedBeforeItsToolsAreSetIsToldAsNotConnected(t *testing.T) {
	t.Parallel()
	for _, names := range [][]string{nil, {"find"}} {
		f := newFixture(t)
		f.keep(t, "srv", connectors.Asks, "find")

		got, err := f.built(t, removedOnceRead{f.store}, f.secrets, 200, 16384).SetTools(t.Context(), "srv", names, "free")

		if err != nil || got != gone {
			t.Errorf("SetTools(%q, %q) = %q, %v; want %q, nil", "srv", names, got, err, gone)
		}
	}
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")

	_, _, refused := card(t, provider(t, f.built(t, removedOnceRead{f.store}, f.secrets, 200, 16384)), "connectors_set_tools", `{"connector":"srv","state":"free"}`)

	if refused != gone {
		t.Errorf("the card of %q refuses with %q; want %q", "connectors_set_tools", refused, gone)
	}
}

func TestPipelineAConnectorRemovedTwiceAtOnceIsRemoved(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "find")

	got, err := f.built(t, removedOnceRead{f.store}, f.secrets, 200, 16384).Remove(t.Context(), "srv")

	if want := "Title of srv is removed."; err != nil || got != want {
		t.Errorf("Remove(%q) of a connector removed meanwhile = %q, %v; want %q, nil", "srv", got, err, want)
	}
}

func TestPipelineASignInRemovedBeforeACallRenewsItIsTheCallsFailure(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Renews: true})
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"token":"t1"}`)
	f.reach = meanwhile{f.servers, func() {
		if err := f.secrets.Delete(t.Context(), f.oauth(t, "srv")); err != nil {
			t.Errorf("Delete(%q) = %v; want nil", "oauth/srv", err)
		}
	}}

	got, err := provider(t, f.built(t, f.store, f.secrets, 200, 16384)).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if want := "Title of srv did not answer: its sign-in was removed"; err != nil || !got.IsError || got.Content != want {
		t.Errorf("Call(%q) = %+v, %v; want the error result %q, nil", "srv_find", got, err, want)
	}
}
