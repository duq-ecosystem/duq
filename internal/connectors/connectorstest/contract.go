// Package connectorstest holds the contracts of the store of connectors, of the servers and of the registry, each as
// one suite of tests, and the store, with the secrets of its connectors, the servers (Servers, Server, Request) and the registry (Registry) in memory that
// pass them, which a test prepares to answer for the outside. It is imported by tests only.
package connectorstest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Stores is a store of the connectors and of what was decided of them.
type Stores interface {
	connectors.Store
	connectors.Decisions
}

// Contract runs the contract of the store of connectors and of their decisions against the stores open returns, a new
// empty one for each test, with the store of secrets of the same database: a secret of a connector goes with it.
func Contract(t *testing.T, open func(t *testing.T) (Stores, secrets.Store)) {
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
		{name: "a_package_is_kept_with_its_connector", run: func(t *testing.T, s Stores) {
			want := sample("a")
			want.URL, want.Transport = "", connectors.Stdio
			want.Package = &connectors.Package{
				Type: connectors.NPM, Identifier: "@example/notes", Version: "1.2.0", Arguments: []string{"serve"},
			}
			want.Headers = []connectors.Header{{Name: "NOTES_KEY", Description: "The key", Required: true}}
			want.ID = add(t, s, want).ID
			add(t, s, sample("b"))

			got, err := s.Get(t.Context(), "a")
			listed, listErr := s.List(t.Context())

			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Get(%q) = %+v, %v; want %+v, nil", "a", got, err, want)
			}
			if listErr != nil || len(listed) != 2 || !reflect.DeepEqual(listed[0].Connector, want) || listed[1].Connector.Package != nil {
				t.Errorf("List() = %+v, %v; want %+v and a connector without a package", listed, listErr, want)
			}
		}},
		// Pipeline: Store persists pre-registered OAuth provider metadata on connectors
		{name: "an_oauth_provider_is_kept_with_its_connector_without_sharing_memory", run: func(t *testing.T, s Stores) {
			given := sample("a")
			given.Headers = nil
			given.OAuth = &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
				Issuer:   "https://accounts.google.com",
				ClientID: "google-cid",
				TokenURL: "https://duq.example/oauth/token/google",
				Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
				Params:   map[string]string{"access_type": "offline", "prompt": "consent"},
			}
			want := given
			want.OAuth = given.OAuth.Clone()

			added := add(t, s, given)
			want.ID = added.ID
			given.OAuth.Scopes[0] = "mutated-caller"
			given.OAuth.Params["access_type"] = "online"
			added.OAuth.Scopes[0] = "mutated-added"
			added.OAuth.Params["prompt"] = "none"
			add(t, s, sample("b"))

			first, err := s.Get(t.Context(), "a")
			if err != nil || !reflect.DeepEqual(first, want) {
				t.Fatalf("Get(%q) = %+v (oauth=%+v), %v; want %+v (oauth=%+v), nil", "a", first, first.OAuth, err, want, want.OAuth)
			}
			first.OAuth.Scopes[0] = "mutated-get"
			first.OAuth.Params["access_type"] = "mutated"

			got, err := s.Get(t.Context(), "a")
			listed, listErr := s.List(t.Context())

			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Get(%q) after mutation = %+v (oauth=%+v), %v; want %+v (oauth=%+v), nil", "a", got, got.OAuth, err, want, want.OAuth)
			}
			if listErr != nil || len(listed) != 2 || !reflect.DeepEqual(listed[0].Connector, want) || listed[1].Connector.OAuth != nil {
				t.Errorf("List() = %+v, %v; want %+v and a connector without an oauth provider", listed, listErr, want)
			}
		}},
		{name: "a_connector_is_given_its_address", run: func(t *testing.T, s Stores) {
			want := sample("a")
			want.URL, want.Transport = "", ""
			want = add(t, s, want)
			other := add(t, s, sample("b"))
			want.URL, want.Transport = "https://own.example/sse", connectors.SSE

			if err := s.SetAddress(t.Context(), want, want.URL, want.Transport); err != nil {
				t.Fatalf("SetAddress(%q) = %v; want nil", "a", err)
			}

			if got, gotOther := kept(t, s, "a"), kept(t, s, "b"); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotOther, other) {
				t.Errorf("the connectors are %+v and %+v; want %+v and %+v", got, gotOther, want, other)
			}
			if err := s.Remove(t.Context(), want); err != nil {
				t.Fatalf("Remove(%q) = %v; want nil", "a", err)
			}
			if err := s.SetAddress(t.Context(), want, want.URL, want.Transport); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("SetAddress(%q) of a removed connector = %v; want %v", "a", err, connectors.ErrNotFound)
			}
		}},
		{name: "a_connector_is_given_the_name_of_its_server_unless_another_has_it", run: func(t *testing.T, s Stores) {
			want, other := add(t, s, sample("a")), add(t, s, sample("b"))
			setState(t, s, "a", connectors.Free, "x")

			if err := s.SetName(t.Context(), want, "b", "B"); err == nil || errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("SetName(%q) of a taken name = %v; want an error that is not %v", "b", err, connectors.ErrNotFound)
			}
			if err := s.SetName(t.Context(), want, "own", "Own"); err != nil {
				t.Fatalf("SetName(%q) = %v; want nil", "own", err)
			}

			want.Name, want.Title = "own", "Own"
			if got, gotOther := kept(t, s, "own"), kept(t, s, "b"); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotOther, other) {
				t.Errorf("the connectors are %+v and %+v; want %+v and %+v", got, gotOther, want, other)
			}
			if _, err := s.Get(t.Context(), "a"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Get(%q) of the former name = %v; want %v", "a", err, connectors.ErrNotFound)
			}
			if err := s.Remove(t.Context(), want); err != nil {
				t.Fatalf("Remove(%q) = %v; want nil", "own", err)
			}
			if err := s.SetName(t.Context(), want, "c", "C"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("SetName(%q) of a removed connector = %v; want %v", "c", err, connectors.ErrNotFound)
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
		{name: "the_connectors_are_listed_by_name_each_with_its_decisions", run: func(t *testing.T, s Stores) {
			if got, err := s.List(t.Context()); err != nil || len(got) != 0 {
				t.Errorf("List() of an empty store = %+v, %v; want none, nil", got, err)
			}
			for _, name := range []string{"b", "c", "a"} {
				add(t, s, sample(name))
			}
			setState(t, s, "b", connectors.Free, "y", "x")
			setState(t, s, "c", connectors.Off, "x")

			got, err := s.List(t.Context())

			want := []connectors.Listed{
				{Connector: sample("a")},
				{Connector: sample("b"), States: map[string]connectors.State{"x": connectors.Free, "y": connectors.Free}},
				{Connector: sample("c"), States: map[string]connectors.State{"x": connectors.Off}},
			}
			if err != nil || !reflect.DeepEqual(plain(got), want) {
				t.Errorf("List() = %+v, %v; want %+v, nil", got, err, want)
			}
		}},
		{name: "a_state_set_again_replaces_the_first_for_that_name_only", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			add(t, s, sample("b"))
			setState(t, s, "b", connectors.Free, "x", "y")

			setState(t, s, "b", connectors.Off, "y", "z")

			want := map[string]connectors.State{"x": connectors.Free, "y": connectors.Off, "z": connectors.Off}
			if got := states(t, s, "b"); !reflect.DeepEqual(got, want) {
				t.Errorf("the decisions of %q = %+v; want %+v", "b", got, want)
			}
			if got := states(t, s, "a"); len(got) != 0 {
				t.Errorf("the decisions of %q = %+v; want none", "a", got)
			}
		}},
		{name: "a_connector_marked_connected_is_listed_connected_with_its_decisions_and_no_link", run: func(t *testing.T, s Stores) {
			added := add(t, s, sample("a"))
			setState(t, s, "a", connectors.Free, "x")
			if _, err := s.SetSignIn(t.Context(), added, "https://as.test/authorize?state=1"); err != nil {
				t.Fatalf("SetSignIn(%q) = %v; want nil", "a", err)
			}

			if err := s.SetConnected(t.Context(), added); err != nil {
				t.Fatalf("SetConnected(%q) = %v; want nil", "a", err)
			}

			got := kept(t, s, "a")
			if !got.Connected || got.SignIn != "" || !reflect.DeepEqual(states(t, s, "a"), map[string]connectors.State{"x": connectors.Free}) {
				t.Errorf("Get(%q) = %+v with the decisions %+v; want it connected, without a link, with x free", "a", got, states(t, s, "a"))
			}
		}},
		{name: "a_removed_connector_is_gone_with_its_decisions_and_a_new_one_of_its_name_has_none", run: func(t *testing.T, s Stores) {
			first := add(t, s, sample("a"))
			add(t, s, sample("b"))
			setState(t, s, "a", connectors.Free, "x")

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
			if got := states(t, s, "a"); len(got) != 0 || second.ID == first.ID {
				t.Errorf("a connector added again has the decisions %+v and the identity %q; want none, and another than %q", got, second.ID, first.ID)
			}
		}},
		{name: "what_is_asked_for_a_removed_connector_leaves_the_one_kept_under_its_name", run: func(t *testing.T, s Stores) {
			first := add(t, s, sample("a"))
			if err := s.Remove(t.Context(), first); err != nil {
				t.Fatalf("Remove(%q) = %v; want nil", "a", err)
			}
			add(t, s, sample("a"))
			setState(t, s, "a", connectors.Off, "x")

			_, link := s.SetSignIn(t.Context(), first, "https://as.test/authorize?state=1")
			for name, err := range map[string]error{
				"SetConnected": s.SetConnected(t.Context(), first), "SetSignIn": link,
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
			if got := states(t, s, "a"); second.Connected || second.SignIn != "" || !reflect.DeepEqual(got, map[string]connectors.State{"x": connectors.Off}) {
				t.Errorf("the connector kept under the name is %+v with the decisions %+v; want it not connected, without a link, with x off", second, got)
			}
		}},
		{name: "the_first_link_of_a_sign_in_is_kept_until_it_is_set_to_none_or_the_connector_is_connected", run: func(t *testing.T, s Stores) {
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
			if err := s.SetConnected(t.Context(), kept(t, s, "a")); err != nil {
				t.Fatalf("SetConnected(%q) = %v; want nil", "a", err)
			}
			if got, err := s.List(t.Context()); err != nil || len(got) != 2 || !got[0].Connector.Connected || got[0].Connector.SignIn+got[1].Connector.SignIn != "" {
				t.Errorf("List() = %+v, %v; want a connected and neither with a link, nil", got, err)
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			s, _ := open(t)
			scenario.run(t, s)
		})
	}
	t.Run("the_two_secrets_of_a_kept_connector_do_not_meet", func(t *testing.T) {
		t.Parallel()
		s, keys := open(t)
		c := add(t, s, sample("a"))
		put(t, keys, secrets.Connector(c.ID), "headers")
		put(t, keys, secrets.OAuth(c.ID), "sign-in")

		if err := keys.Delete(t.Context(), secrets.Connector(c.ID)); err != nil {
			t.Fatalf("Delete(%q) = %v; want nil", secrets.Connector(c.ID), err)
		}

		if value, err := keys.Get(t.Context(), secrets.Connector(c.ID)); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) after its delete = %q, %v; want %v", secrets.Connector(c.ID), value, err, secrets.ErrNotFound)
		}
		if value, err := keys.Get(t.Context(), secrets.OAuth(c.ID)); value != "sign-in" || err != nil {
			t.Errorf("Get(%q) after the delete of %q = %q, %v; want %q, nil", secrets.OAuth(c.ID), secrets.Connector(c.ID), value, err, "sign-in")
		}
	})
	t.Run("a_removed_connector_leaves_none_of_its_secrets_and_every_other", func(t *testing.T) {
		t.Parallel()
		s, keys := open(t)
		removed, other := add(t, s, sample("a")), add(t, s, sample("b"))
		stay := []secrets.Name{secrets.Connector(other.ID), secrets.OAuth(other.ID), secrets.Channel("example")}
		gone := []secrets.Name{secrets.Connector(removed.ID), secrets.OAuth(removed.ID)}
		for _, name := range append(slices.Clone(stay), gone...) {
			put(t, keys, name, "value of "+name.String())
		}

		if err := s.Remove(t.Context(), removed); err != nil {
			t.Fatalf("Remove(%q) = %v; want nil", "a", err)
		}

		for _, name := range gone {
			if value, err := keys.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
				t.Errorf("Get(%q) after the removal of its connector = %q, %v; want %v", name, value, err, secrets.ErrNotFound)
			}
		}
		for _, name := range stay {
			if value, err := keys.Get(t.Context(), name); value != "value of "+name.String() || err != nil {
				t.Errorf("Get(%q) after the removal of another connector = %q, %v; want it as it was, nil", name, value, err)
			}
		}
	})
	t.Run("a_secret_put_for_a_removed_connector_is_refused_and_not_kept", func(t *testing.T) {
		t.Parallel()
		s, keys := open(t)
		removed := add(t, s, sample("a"))
		if err := s.Remove(t.Context(), removed); err != nil {
			t.Fatalf("Remove(%q) = %v; want nil", "a", err)
		}
		add(t, s, sample("a"))

		for _, name := range []secrets.Name{secrets.Connector(removed.ID), secrets.OAuth(removed.ID)} {
			if err := keys.Put(t.Context(), name, "value"); !errors.Is(err, secrets.ErrNoConnector) {
				t.Errorf("Put(%q) for a removed connector = %v; want %v", name, err, secrets.ErrNoConnector)
			}
			if value, err := keys.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
				t.Errorf("Get(%q) after the refused Put = %q, %v; want %v", name, value, err, secrets.ErrNotFound)
			}
		}
	})
}

// put keeps value as the secret name of keys.
func put(t *testing.T, keys secrets.Store, name secrets.Name, value string) {
	t.Helper()
	if err := keys.Put(t.Context(), name, value); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", name, err)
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

// plain returns list with every connector without its identity, and with no decisions where a connector has none.
func plain(list []connectors.Listed) []connectors.Listed {
	out := make([]connectors.Listed, len(list))
	for i, l := range list {
		l.Connector.ID = ""
		if len(l.States) == 0 {
			l.States = nil
		}
		out[i] = l
	}
	return out
}

// states returns the decisions s lists for the connector name.
func states(t *testing.T, s Stores, name string) map[string]connectors.State {
	t.Helper()
	list, err := s.List(t.Context())
	if err != nil {
		t.Fatalf("List() = %v; want nil", err)
	}
	for _, l := range plain(list) {
		if l.Connector.Name == name {
			return l.States
		}
	}
	t.Fatalf("List() holds no connector %q", name)
	return nil
}

// setState sets the state of the tools of the connector name in s.
func setState(t *testing.T, s Stores, name string, st connectors.State, tools ...string) {
	t.Helper()
	if err := s.SetState(t.Context(), kept(t, s, name), tools, st); err != nil {
		t.Fatalf("SetState(%q, %v, %v) = %v; want nil", name, tools, st, err)
	}
}

// opened returns the session the servers open with the server at, failing the test when none is opened.
func opened(t *testing.T, servers connectors.Servers, at connectors.Server) connectors.Session {
	t.Helper()
	session, failed, err := servers.Open(t.Context(), at)
	if err != nil || failed.Occurred() {
		t.Fatalf("Open() = %+v, %v; want a session, no failure, nil", failed, err)
	}
	return session
}

// Down is the address of a server that cannot be reached: the servers of a contract reach none there.
const Down = "https://down.test/mcp"

// ServersContract runs the contract of the port connectors.Servers against what open returns, new for each case: the
// servers, and where the server that serves s is reached. Of s, the contract sets the tools, the result of a call,
// and the failure of a server that answers 401 or answers with an error of its own; no server is reached at Down.
func ServersContract(t *testing.T, open func(t *testing.T, s Server) (connectors.Servers, connectors.Server)) {
	t.Helper()
	listed := []connectors.Definition{
		{Name: "a", Description: "Does a", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "b", Description: "Does b", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
	asked := errors.New("the server did not do what it was asked")
	signing := Server{Tools: listed, Failure: connectors.Failure{Refused: true, Cause: asked}}
	scenarios := []struct {
		name string
		run  func(t *testing.T)
	}{
		{name: "the_tools_a_server_lists_are_returned_in_a_session_that_goes_on", run: func(t *testing.T) {
			servers, at := open(t, Server{Tools: listed})
			session := opened(t, servers, at)
			defer session.Close()
			changed := session.Changed()

			got, failed, err := session.Tools(t.Context())

			if err != nil || failed.Occurred() || !reflect.DeepEqual(got, listed) {
				t.Fatalf("Tools() = %+v, %+v, %v; want %+v, no failure, nil", got, failed, err, listed)
			}
			select {
			case <-changed:
				t.Errorf("the session of a server that said nothing says that its list changed")
			case <-session.Ended():
				t.Errorf("the session of a server that answered is ended")
			default:
			}
		}},
		{name: "a_session_has_the_name_the_server_gives_itself_and_its_title_or_the_name_for_none", run: func(t *testing.T) {
			for _, c := range []struct{ title, want string }{{title: "Own Notes", want: "Own Notes"}, {want: "own"}} {
				servers, at := open(t, Server{Tools: listed, Name: "own", Title: c.title})
				session := opened(t, servers, at)
				defer session.Close()

				introduced, ok := session.(connectors.Introduced)
				if !ok {
					t.Fatal("the session does not say who its server is")
				}
				if name, title := introduced.Introduction(); name != "own" || title != c.want {
					t.Errorf("Introduction() = %q, %q; want %q, %q", name, title, "own", c.want)
				}
			}
		}},
		{name: "every_call_of_a_session_returns_the_servers_result", run: func(t *testing.T) {
			servers, at := open(t, Server{Tools: listed, Result: tools.Result{Content: "found"}})
			session := opened(t, servers, at)
			defer session.Close()

			for range 2 {
				got, failed, err := session.Call(t.Context(), "b", json.RawMessage(`{"q":"w"}`))

				if err != nil || failed.Occurred() || !got.Equal(tools.Result{Content: "found"}) {
					t.Errorf("Call(b) = %+v, %+v, %v; want the result found, no failure, nil", got, failed, err)
				}
			}
		}},
		{name: "what_a_server_did_instead_is_a_failure_with_a_cause_and_no_error_refused_for_a_401_alone", run: func(t *testing.T) {
			for _, c := range []struct {
				name    string
				failure connectors.Failure
				address string
			}{
				{name: "answers 401", failure: connectors.Failure{Refused: true, Cause: asked}},
				{name: "answers with an error of its own", failure: connectors.Failure{Cause: asked}},
				{name: "cannot be reached", address: Down},
			} {
				servers, at := open(t, Server{Tools: listed, Failure: c.failure})
				at.URL = cmp.Or(c.address, at.URL)

				session, failed, err := servers.Open(t.Context(), at)

				if err != nil || session != nil || failed.Refused != c.failure.Refused || failed.Cause == nil {
					t.Errorf("Open() of a server that %s = %v, %+v, %v; want no session, a failure with a cause, refused: %t, nil",
						c.name, session, failed, err, c.failure.Refused)
				}
			}
		}},
		{name: "a_sign_in_over_sse_is_no_sign_in", run: func(t *testing.T) {
			servers, at := open(t, signing)
			at.Transport, at.OAuth = connectors.SSE, unsigned(&Grants{})

			_, failed, err := servers.SignIn(t.Context(), at, func(context.Context, string, string) (connectors.Authorization, error) {
				t.Error("SignIn() over SSE asked the fetch; want no sign-in")
				return connectors.Authorization{}, nil
			})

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
			})

			if err != nil || failed.Occurred() || !reflect.DeepEqual(got, listed) {
				t.Errorf("SignIn() = %+v, %+v, %v; want %+v, no failure, nil", got, failed, err, listed)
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
				})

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
	notes := connectors.Entry{Name: "io.example/notes", Title: "Notes", Description: "About notes", Packages: []connectors.Published{
		{
			Type: connectors.NPM, Identifier: "@example/notes", Version: "1.2.0", Transport: connectors.Stdio,
			Arguments: []connectors.Argument{{Value: "serve", Required: true}, {Name: "--root"}, {Name: "--start", Required: true, Boolean: true}},
			Variables: []connectors.Header{{Name: "NOTES_KEY", Description: "The key", Required: true}, {Name: "MODE", Value: "fast"}},
		},
		{Type: "oci", Identifier: "example.test/notes:1.2.0", Transport: connectors.Stdio},
	}}
	held := Registry{Entries: []connectors.Entry{docs, weather, notes}}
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
		{name: "an_entry_has_its_packages", run: func(t *testing.T) {
			got, err := open(t, held).Get(t.Context(), notes.Name)

			if err != nil || !reflect.DeepEqual(got, notes) {
				t.Errorf("Get(%q) = %+v, %v; want %+v, nil", notes.Name, got, err, notes)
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
