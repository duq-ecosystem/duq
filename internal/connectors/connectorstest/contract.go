// Package connectorstest holds the contracts of the store of connectors, of the servers and of the registry, each as
// one suite of tests, and the store, the servers (Servers, Server, Request) and the registry (Registry) in memory that
// pass them, which a test prepares to answer for the outside. It is imported by tests only.
package connectorstest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Stores is a store of the connectors and of their tools.
type Stores interface {
	connectors.Store
	connectors.ToolStore
}

// Contract runs the contract of the store of connectors and of their tools against the stores open returns, a new
// empty one for each test.
func Contract(t *testing.T, open func(t *testing.T) Stores) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, s Stores)
	}{
		{name: "an_added_connector_is_read_back_not_connected", run: func(t *testing.T, s Stores) {
			given := sample("a")
			given.ID, given.Connected = "given", true

			added := add(t, s, given)

			want := sample("a")
			want.ID = added.ID
			if added.ID == "" || added.ID == "given" || !reflect.DeepEqual(added, want) {
				t.Errorf("Add(%q) = %+v; want %+v with an identity of the store's", "a", added, want)
			}
			if got, err := s.Get(t.Context(), "a"); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Get(%q) = %+v, %v; want %+v, nil", "a", got, err, want)
			}
			if _, err := s.Get(t.Context(), "b"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Get(%q) of an absent connector = %v; want %v", "b", err, connectors.ErrNotFound)
			}
		}},
		{name: "a_connector_without_headers_is_read_back_without_headers", run: func(t *testing.T, s Stores) {
			want := sample("a")
			want.Headers = nil
			add(t, s, want)

			got, err := s.Get(t.Context(), "a")

			if err != nil || len(got.Headers) != 0 {
				t.Errorf("Get(%q) = %+v, %v; want no headers, nil", "a", got, err)
			}
		}},
		{name: "a_taken_name_keeps_the_first_connector", run: func(t *testing.T, s Stores) {
			first := add(t, s, sample("a"))
			second := sample("a")
			second.Title, second.URL, second.SignIn = "Another", "https://another.example/mcp", "https://as.test/authorize?state=2"

			if got, err := s.Add(t.Context(), second); err != nil || !reflect.DeepEqual(got, first) {
				t.Errorf("Add(%q) of a taken name = %+v, %v; want the first connector %+v, nil", second.Name, got, err, first)
			}
			if got, err := s.Get(t.Context(), "a"); err != nil || !reflect.DeepEqual(got, first) {
				t.Errorf("Get(%q) = %+v, %v; want the first connector %+v, nil", "a", got, err, first)
			}
		}},
		{name: "the_connectors_are_listed_by_name", run: func(t *testing.T, s Stores) {
			if got, err := s.List(t.Context()); err != nil || len(got) != 0 {
				t.Errorf("List() of an empty store = %+v, %v; want none, nil", got, err)
			}
			for _, name := range []string{"b", "c", "a"} {
				add(t, s, sample(name))
			}
			setTools(t, s, "b", tool(1, "y", connectors.Free), tool(0, "x", connectors.Asks))

			got, err := s.List(t.Context())

			listed := []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Free)}
			want := []connectors.Listed{{Connector: sample("a")}, {Connector: sample("b"), Tools: listed}, {Connector: sample("c")}}
			want[1].Connector.Connected = true
			if err != nil || !reflect.DeepEqual(plain(got), want) {
				t.Errorf("List() = %+v, %v; want %+v, nil", got, err, want)
			}
		}},
		{name: "set_tools_are_read_back_by_position_and_mark_the_connector_connected", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			add(t, s, sample("b"))
			setTools(t, s, "a", tool(0, "old", connectors.Free))

			setTools(t, s, "a", tool(1, "y", connectors.Free), tool(0, "x", connectors.Asks))

			want := []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Free)}
			if got := readTools(t, s, "a"); !reflect.DeepEqual(got, want) {
				t.Errorf("Tools(%q) = %+v; want %+v", "a", got, want)
			}
			if got := readTools(t, s, "b"); len(got) != 0 {
				t.Errorf("Tools(%q) of a connector without tools = %+v; want none", "b", got)
			}
			if got := kept(t, s, "a"); !got.Connected {
				t.Errorf("Get(%q) = %+v; want it connected", "a", got)
			}
		}},
		{name: "a_store_keeps_the_states_it_is_given", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			setTools(t, s, "a", tool(0, "x", connectors.Free), tool(1, "y", connectors.Off))
			var given []connectors.Tool

			err := s.ReplaceTools(t.Context(), kept(t, s, "a"), func(present []connectors.Tool) []connectors.Tool {
				given = present
				return []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks)}
			})

			if want := []connectors.Tool{tool(0, "x", connectors.Free), tool(1, "y", connectors.Off)}; err != nil || !reflect.DeepEqual(given, want) {
				t.Errorf("ReplaceTools(%q) = %v and gave %+v; want nil and %+v", "a", err, given, want)
			}
			if got, want := readTools(t, s, "a"), []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks)}; !reflect.DeepEqual(got, want) {
				t.Errorf("Tools(%q) = %+v; want %+v", "a", got, want)
			}
		}},
		{name: "a_state_set_is_read_back_for_that_tool_only", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			add(t, s, sample("b"))
			setTools(t, s, "a", tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks), tool(2, "z", connectors.Asks))
			setTools(t, s, "b", tool(0, "x", connectors.Asks))

			setState(t, s, "a", connectors.Off, "x", "z")

			want := []connectors.Tool{tool(0, "x", connectors.Off), tool(1, "y", connectors.Asks), tool(2, "z", connectors.Off)}
			if got := readTools(t, s, "a"); !reflect.DeepEqual(got, want) {
				t.Errorf("Tools(%q) = %+v; want %+v", "a", got, want)
			}
			if got := readTools(t, s, "b"); !reflect.DeepEqual(got, []connectors.Tool{tool(0, "x", connectors.Asks)}) {
				t.Errorf("Tools(%q) of another connector = %+v; want it unchanged, %+v", "b", got, []connectors.Tool{tool(0, "x", connectors.Asks)})
			}
		}},
		{name: "a_state_set_before_a_replacement_that_reorders_the_tools_lands_on_the_tool_of_its_name", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			setTools(t, s, "a", tool(0, "a", connectors.Asks), tool(1, "b", connectors.Asks))
			setState(t, s, "a", connectors.Free, "a")

			reorder(t, s, "a")

			if got, want := readTools(t, s, "a"), []connectors.Tool{tool(0, "b", connectors.Asks), tool(1, "a", connectors.Free)}; !reflect.DeepEqual(got, want) {
				t.Errorf("Tools(%q) = %+v; want %+v", "a", got, want)
			}
		}},
		{name: "a_state_set_after_a_replacement_that_reorders_the_tools_lands_on_the_tool_of_its_name", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			setTools(t, s, "a", tool(0, "a", connectors.Asks), tool(1, "b", connectors.Asks))
			reorder(t, s, "a")

			setState(t, s, "a", connectors.Free, "a")

			if got, want := readTools(t, s, "a"), []connectors.Tool{tool(0, "b", connectors.Asks), tool(1, "a", connectors.Free)}; !reflect.DeepEqual(got, want) {
				t.Errorf("Tools(%q) = %+v; want %+v", "a", got, want)
			}
		}},
		{name: "a_removed_connector_is_gone_with_its_tools_and_a_new_one_of_its_name_has_none", run: func(t *testing.T, s Stores) {
			first := add(t, s, sample("a"))
			add(t, s, sample("b"))
			setTools(t, s, "a", tool(0, "x", connectors.Free))

			if err := s.Remove(t.Context(), first); err != nil {
				t.Fatalf("Remove(%q) = %v; want nil", "a", err)
			}

			if _, err := s.Get(t.Context(), "a"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Get(%q) of a removed connector = %v; want %v", "a", err, connectors.ErrNotFound)
			}
			if got, err := s.List(t.Context()); err != nil || !reflect.DeepEqual(plain(got), []connectors.Listed{{Connector: sample("b")}}) {
				t.Errorf("List() = %+v, %v; want %q alone, nil", got, err, "b")
			}
			second := add(t, s, sample("a"))
			if got := readTools(t, s, "a"); len(got) != 0 || second.ID == first.ID {
				t.Errorf("a connector added again has the tools %+v and the identity %q; want none, and another than %q", got, second.ID, first.ID)
			}
		}},
		{name: "what_is_asked_for_a_removed_connector_leaves_the_one_kept_under_its_name", run: func(t *testing.T, s Stores) {
			first := add(t, s, sample("a"))
			if err := s.Remove(t.Context(), first); err != nil {
				t.Fatalf("Remove(%q) = %v; want nil", "a", err)
			}
			add(t, s, sample("a"))
			setTools(t, s, "a", tool(0, "x", connectors.Asks))
			none := func([]connectors.Tool) []connectors.Tool { return nil }

			_, read := s.Tools(t.Context(), first)
			_, link := s.SetSignIn(t.Context(), first, "https://as.test/authorize?state=1")
			for name, err := range map[string]error{
				"ReplaceTools": s.ReplaceTools(t.Context(), first, none), "Tools": read, "SetSignIn": link,
				"SetState": s.SetState(t.Context(), first, []string{"x"}, connectors.Free),
			} {
				if !errors.Is(err, connectors.ErrNotFound) {
					t.Errorf("%s of a removed connector = %v; want %v", name, err, connectors.ErrNotFound)
				}
			}
			if err := s.Remove(t.Context(), first); err != nil {
				t.Errorf("Remove(%q) again = %v; want nil", "a", err)
			}
			second := kept(t, s, "a")
			if got := readTools(t, s, "a"); !second.Connected || second.SignIn != "" || !reflect.DeepEqual(got, []connectors.Tool{tool(0, "x", connectors.Asks)}) {
				t.Errorf("the connector kept under the name is %+v with the tools %+v; want it connected, without a link, with x asking", second, got)
			}
		}},
		{name: "the_first_link_of_a_sign_in_is_kept_until_it_is_set_to_none_or_the_tools_are_replaced", run: func(t *testing.T, s Stores) {
			given, second := sample("a"), sample("b")
			given.SignIn, second.SignIn = "https://as.test/authorize?state=1", "https://as.test/authorize?state=2"
			add(t, s, given)
			add(t, s, sample("b"))
			set := func(name, link, held string) {
				t.Helper()
				if got, err := s.SetSignIn(t.Context(), kept(t, s, name), link); err != nil || got != held {
					t.Fatalf("SetSignIn(%q, %q) = %q, %v; want %q, nil", name, link, got, err, held)
				}
			}
			set("b", second.SignIn, second.SignIn)
			set("b", given.SignIn, second.SignIn)
			if got, err := s.List(t.Context()); err != nil || !reflect.DeepEqual(plain(got), []connectors.Listed{{Connector: sample("a")}, {Connector: second}}) {
				t.Errorf("List() = %+v, %v; want %q without a link and %q with %q, nil", got, err, "a", "b", second.SignIn)
			}
			set("b", "", "")
			set("a", given.SignIn, given.SignIn)
			setTools(t, s, "a", tool(0, "x", connectors.Asks))
			if got, err := s.List(t.Context()); err != nil || len(got) != 2 || !got[0].Connector.Connected || got[0].Connector.SignIn+got[1].Connector.SignIn != "" {
				t.Errorf("List() = %+v, %v; want a connected and neither with a link, nil", got, err)
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) { t.Parallel(); scenario.run(t, open(t)) })
	}
}

// sample returns a connector named name with two headers.
func sample(name string) connectors.Connector {
	return connectors.Connector{
		Name: name, Title: "Title of " + name, URL: "https://" + name + ".example/mcp", Transport: connectors.StreamableHTTP,
		Headers: []connectors.Header{
			{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
			{Name: "X-Region", Description: "The region"},
		},
	}
}

// add keeps c in s and returns it as it is kept.
func add(t *testing.T, s Stores, c connectors.Connector) connectors.Connector {
	t.Helper()
	added, err := s.Add(t.Context(), c)
	if err != nil {
		t.Fatalf("Add(%q) = %v; want nil", c.Name, err)
	}
	return added
}

// kept returns the connector name of s.
func kept(t *testing.T, s Stores, name string) connectors.Connector {
	t.Helper()
	c, err := s.Get(t.Context(), name)
	if err != nil {
		t.Fatalf("Get(%q) = %v; want nil", name, err)
	}
	return c
}

// plain returns list with every connector without its identity, and with no tools where a connector has none.
func plain(list []connectors.Listed) []connectors.Listed {
	out := make([]connectors.Listed, len(list))
	for i, l := range list {
		l.Connector.ID = ""
		if len(l.Tools) == 0 {
			l.Tools = nil
		}
		out[i] = l
	}
	return out
}

// tool returns a tool at position named name in the state st.
func tool(position int, name string, st connectors.State) connectors.Tool {
	return connectors.Tool{
		Position: position, Name: name, Description: "Does " + name,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`), State: st,
	}
}

// setTools replaces the tools of the connector name in s by tools.
func setTools(t *testing.T, s Stores, name string, tools ...connectors.Tool) {
	t.Helper()
	if err := s.ReplaceTools(t.Context(), kept(t, s, name), func([]connectors.Tool) []connectors.Tool { return tools }); err != nil {
		t.Fatalf("ReplaceTools(%q) = %v; want nil", name, err)
	}
}

// reorder replaces the two tools of the connector name in s by the same two, the second first, each with its state.
func reorder(t *testing.T, s Stores, name string) {
	t.Helper()
	if err := s.ReplaceTools(t.Context(), kept(t, s, name), func(present []connectors.Tool) []connectors.Tool {
		return []connectors.Tool{tool(0, present[1].Name, present[1].State), tool(1, present[0].Name, present[0].State)}
	}); err != nil {
		t.Fatalf("ReplaceTools(%q) = %v; want nil", name, err)
	}
}

// readTools returns the tools of the connector name in s.
func readTools(t *testing.T, s Stores, name string) []connectors.Tool {
	t.Helper()
	got, err := s.Tools(t.Context(), kept(t, s, name))
	if err != nil {
		t.Fatalf("Tools(%q) = %v; want nil", name, err)
	}
	return got
}

// setState sets the state of the tools of the connector name in s.
func setState(t *testing.T, s Stores, name string, st connectors.State, tools ...string) {
	t.Helper()
	if err := s.SetState(t.Context(), kept(t, s, name), tools, st); err != nil {
		t.Fatalf("SetState(%q, %v, %v) = %v; want nil", name, tools, st, err)
	}
}

// ServersContract runs the contract of the port connectors.Servers against what open returns, new for each case: the
// servers, and where the server that serves s is reached. Of s, the contract sets the tools, the result of a call,
// and the kind of the failure of a server that answers 401, answers with an error of its own or cannot be reached.
func ServersContract(t *testing.T, open func(t *testing.T, s Server) (connectors.Servers, connectors.Server)) {
	t.Helper()
	listed := []connectors.Definition{
		{Name: "a", Description: "Does a", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "b", Description: "Does b", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
	asked := errors.New("the server did not do what it was asked")
	signing := Server{Tools: listed, Failure: connectors.Failure{Kind: connectors.Refused, Cause: asked}}
	scenarios := []struct {
		name string
		run  func(t *testing.T)
	}{
		{name: "the_tools_a_server_lists_are_returned", run: func(t *testing.T) {
			servers, at := open(t, Server{Tools: listed})

			got, failed, err := servers.Tools(t.Context(), at, len(listed))

			if err != nil || failed.Kind != 0 || !reflect.DeepEqual(got, connectors.Listing{Definitions: listed}) {
				t.Errorf("Tools() = %+v, %+v, %v; want %+v and no more, no failure, nil", got, failed, err, listed)
			}
		}},
		{name: "the_tools_past_the_limit_are_counted_and_not_returned", run: func(t *testing.T) {
			servers, at := open(t, Server{Tools: listed})

			got, failed, err := servers.Tools(t.Context(), at, 1)

			if want := (connectors.Listing{Definitions: listed[:1], More: 1}); err != nil || failed.Kind != 0 || !reflect.DeepEqual(got, want) {
				t.Errorf("Tools() with the limit 1 = %+v, %+v, %v; want %+v, no failure, nil", got, failed, err, want)
			}
		}},
		{name: "a_call_returns_the_servers_result", run: func(t *testing.T) {
			servers, at := open(t, Server{Tools: listed, Result: tools.Result{Content: "found"}})

			got, failed, err := servers.Call(t.Context(), at, "b", json.RawMessage(`{"q":"w"}`))

			if err != nil || failed.Kind != 0 || got != (tools.Result{Content: "found"}) {
				t.Errorf("Call(b) = %+v, %+v, %v; want the result found, no failure, nil", got, failed, err)
			}
		}},
		{name: "what_a_server_did_instead_is_a_failure_of_its_kind_with_a_cause_and_no_error", run: func(t *testing.T) {
			for _, kind := range []connectors.Kind{connectors.Refused, connectors.Answered, connectors.Unreachable} {
				servers, at := open(t, Server{Tools: listed, Failure: connectors.Failure{Kind: kind, Cause: asked}})

				_, listing, err := servers.Tools(t.Context(), at, len(listed))
				_, calling, callErr := servers.Call(t.Context(), at, "b", json.RawMessage(`{}`))

				if err != nil || callErr != nil || listing.Kind != kind || calling.Kind != kind || listing.Cause == nil || calling.Cause == nil {
					t.Errorf("Tools(), Call(b) of a server of the kind %d = %+v, %v and %+v, %v; want failures of that kind with a cause, nil",
						kind, listing, err, calling, callErr)
				}
			}
		}},
		{name: "a_sign_in_over_sse_is_no_sign_in", run: func(t *testing.T) {
			servers, at := open(t, signing)
			at.Transport, at.OAuth = connectors.SSE, unsigned(&Grants{})

			_, failed, err := servers.SignIn(t.Context(), at, func(context.Context, string, string) (connectors.Authorization, error) {
				t.Error("SignIn() over SSE asked the fetch; want no sign-in")
				return connectors.Authorization{}, nil
			}, len(listed))

			if err != nil || !errors.Is(failed.Cause, connectors.ErrNoSignIn) {
				t.Errorf("SignIn() over SSE = %+v, %v; want a failure whose cause is %v, nil", failed, err, connectors.ErrNoSignIn)
			}
		}},
		{name: "a_sign_in_gives_fetch_a_link_with_its_state_keeps_the_grant_and_returns_the_tools", run: func(t *testing.T) {
			servers, at := open(t, signing)
			kept := &Grants{}
			at.OAuth = unsigned(kept)
			var link, given string

			got, failed, err := servers.SignIn(t.Context(), at, func(_ context.Context, l, state string) (connectors.Authorization, error) {
				link, given = l, state
				return connectors.Authorization{Code: "code", State: state}, nil
			}, 1)

			if want := (connectors.Listing{Definitions: listed[:1], More: 1}); err != nil || failed.Kind != 0 || !reflect.DeepEqual(got, want) {
				t.Errorf("SignIn() with the limit 1 = %+v, %+v, %v; want %+v, no failure, nil", got, failed, err, want)
			}
			if u, err := url.Parse(link); err != nil || given == "" || u.Query().Get("state") != given {
				t.Errorf("SignIn() gave the fetch the link %q and the state %q; want a link with its state", link, given)
			}
			if len(kept.Kept) != 1 {
				t.Errorf("SignIn() kept the grants %s; want one", kept.Kept)
			}
		}},
		{name: "a_refusal_of_the_fetch_is_the_cause_of_the_failure_and_an_error_of_the_fetch_or_of_keep_is_the_error", run: func(t *testing.T) {
			refusal, broken := connectors.RefusalError{Code: "access_denied"}, errors.New("the store is broken")
			for name, with := range map[string]struct {
				grants     *Grants
				fetched    error
				cause, err error
			}{
				"a refusal of the fetch": {grants: &Grants{}, fetched: refusal, cause: refusal},
				"an error of the fetch":  {grants: &Grants{}, fetched: broken, err: broken},
				"an error of Keep":       {grants: &Grants{Failed: broken}, err: broken},
			} {
				servers, at := open(t, signing)
				at.OAuth = unsigned(with.grants)

				_, failed, err := servers.SignIn(t.Context(), at, func(_ context.Context, _, state string) (connectors.Authorization, error) {
					return connectors.Authorization{Code: "code", State: state}, with.fetched
				}, len(listed))

				if !errors.Is(err, with.err) || !errors.Is(failed.Cause, with.cause) || len(with.grants.Kept) != 0 {
					t.Errorf("SignIn() with %s = %+v, %v, keeping %s; want the cause %v, the error %v, and no grant",
						name, failed, err, with.grants.Kept, with.cause, with.err)
				}
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) { t.Parallel(); scenario.run(t) })
	}
}

// unsigned returns the OAuth of a server Duq has not signed in to, whose grants are g.
func unsigned(g *Grants) *connectors.OAuth {
	return &connectors.OAuth{
		Client: connectors.ClientMetadata{
			ClientID: "https://duq.test/oauth/client.json", ClientName: "Duq", RedirectURIs: []string{"https://duq.test/oauth/callback"},
			GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"}, TokenEndpointAuthMethod: "none",
		},
		Grants: g,
	}
}

// Grants are the grants of a server in memory: Kept holds every grant kept, the last one the grant in force, and
// Failed, when it is not nil, is what every keeping and renewal fails with.
type Grants struct {
	mu     sync.Mutex
	Kept   []json.RawMessage
	Failed error
}

// Keep keeps the grant as the one in force.
func (g *Grants) Keep(_ context.Context, grant json.RawMessage) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Failed == nil {
		g.Kept = append(g.Kept, grant)
	}
	return g.Failed
}

// Renew gives renew the grant in force and keeps what it returns when that differs, or returns
// connectors.ErrSignedOut when none is kept.
func (g *Grants) Renew(_ context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Failed != nil {
		return g.Failed
	}
	if len(g.Kept) == 0 {
		return connectors.ErrSignedOut
	}
	last := g.Kept[len(g.Kept)-1]
	renewed, err := renew(last)
	if err == nil && !bytes.Equal(renewed, last) {
		g.Kept = append(g.Kept, renewed)
	}
	return err
}

// RegistryContract runs the contract of the port connectors.Registry against the registry open returns for r, new for
// each case: one that holds the entries of r as its active servers, and fails every request when r.Err is not nil.
func RegistryContract(t *testing.T, open func(t *testing.T, r Registry) connectors.Registry) {
	t.Helper()
	docs := connectors.Entry{Name: "io.example/docs", Title: "Docs", Description: "About docs", Remotes: []connectors.Remote{
		{Transport: connectors.StreamableHTTP, URL: "https://docs.test/mcp", Headers: []connectors.Header{
			{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
		}},
	}}
	weather := connectors.Entry{Name: "io.example/weather", Title: "Weather", Description: "About weather",
		Remotes: []connectors.Remote{{Transport: connectors.SSE, URL: "https://weather.test/sse"}}}
	held := Registry{Entries: []connectors.Entry{docs, weather}}
	scenarios := []struct {
		name string
		run  func(t *testing.T)
	}{
		{name: "a_search_returns_the_entries_whose_name_has_the_words", run: func(t *testing.T) {
			got, err := open(t, held).Search(t.Context(), "docs")

			if want := []connectors.Entry{docs}; err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Search(%q) = %+v, %v; want %+v, nil", "docs", got, err, want)
			}
		}},
		{name: "a_get_returns_the_entry_of_a_name", run: func(t *testing.T) {
			got, err := open(t, held).Get(t.Context(), weather.Name)

			if err != nil || !reflect.DeepEqual(got, weather) {
				t.Errorf("Get(%q) = %+v, %v; want %+v, nil", weather.Name, got, err, weather)
			}
		}},
		{name: "a_get_of_a_name_the_registry_does_not_hold_is_an_error", run: func(t *testing.T) {
			if got, err := open(t, held).Get(t.Context(), "io.example/missing"); err == nil {
				t.Errorf("Get(%q) = %+v, nil; want an error", "io.example/missing", got)
			}
		}},
		{name: "a_registry_that_fails_is_the_error_of_both_methods", run: func(t *testing.T) {
			failing := held
			failing.Err = errors.New("the registry is down")
			r := open(t, failing)

			_, searched := r.Search(t.Context(), "docs")
			_, got := r.Get(t.Context(), docs.Name)

			if searched == nil || got == nil {
				t.Errorf("Search and Get of a registry that fails = %v and %v; want an error of both", searched, got)
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) { t.Parallel(); scenario.run(t) })
	}
}
