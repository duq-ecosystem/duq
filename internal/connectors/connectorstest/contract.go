// Package connectorstest holds the contract of the store of connectors as one suite of tests, and the store in memory
// that passes it; and the servers (Servers, Server, Request) and the registry (Registry) in memory that a test
// prepares to answer for the outside. It is imported by tests only.
package connectorstest

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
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
			want := sample("a")
			want.Connected = true
			add(t, s, want)

			got, err := s.Get(t.Context(), "a")

			want.Connected = false
			if err != nil || !reflect.DeepEqual(got, want) {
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
		{name: "a_taken_name_is_refused_and_keeps_the_first_connector", run: func(t *testing.T, s Stores) {
			first := sample("a")
			add(t, s, first)
			second := sample("a")
			second.Title = "Another"

			err := s.Add(t.Context(), second)

			if !errors.Is(err, connectors.ErrExists) {
				t.Errorf("Add(%q) of a taken name = %v; want %v", second.Name, err, connectors.ErrExists)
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

			got, err := s.List(t.Context())

			want := []connectors.Connector{sample("a"), sample("b"), sample("c")}
			if err != nil || !reflect.DeepEqual(got, want) {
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
			connected := sample("a")
			connected.Connected = true
			if got, err := s.Get(t.Context(), "a"); err != nil || !reflect.DeepEqual(got, connected) {
				t.Errorf("Get(%q) = %+v, %v; want %+v, nil", "a", got, err, connected)
			}
			if err := s.ReplaceTools(t.Context(), "c", func([]connectors.Tool) []connectors.Tool { return nil }); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("ReplaceTools(%q) of an absent connector = %v; want %v", "c", err, connectors.ErrNotFound)
			}
			if _, err := s.Tools(t.Context(), "c"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Tools(%q) of an absent connector = %v; want %v", "c", err, connectors.ErrNotFound)
			}
		}},
		{name: "a_store_keeps_the_states_it_is_given", run: func(t *testing.T, s Stores) {
			add(t, s, sample("a"))
			setTools(t, s, "a", tool(0, "x", connectors.Free), tool(1, "y", connectors.Off))
			var given []connectors.Tool

			err := s.ReplaceTools(t.Context(), "a", func(present []connectors.Tool) []connectors.Tool {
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
		{name: "a_state_set_of_an_absent_connector_is_not_found", run: func(t *testing.T, s Stores) {
			if err := s.SetState(t.Context(), "b", []string{"x"}, connectors.Free); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("SetState(%q, [x]) of an absent connector = %v; want %v", "b", err, connectors.ErrNotFound)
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
			add(t, s, sample("a"))
			add(t, s, sample("b"))
			setTools(t, s, "a", tool(0, "x", connectors.Free))

			if err := s.Remove(t.Context(), "a"); err != nil {
				t.Fatalf("Remove(%q) = %v; want nil", "a", err)
			}

			if _, err := s.Get(t.Context(), "a"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Get(%q) of a removed connector = %v; want %v", "a", err, connectors.ErrNotFound)
			}
			if got, err := s.List(t.Context()); err != nil || !reflect.DeepEqual(got, []connectors.Connector{sample("b")}) {
				t.Errorf("List() = %+v, %v; want %+v, nil", got, err, []connectors.Connector{sample("b")})
			}
			add(t, s, sample("a"))
			if got := readTools(t, s, "a"); len(got) != 0 {
				t.Errorf("Tools(%q) of a connector added again = %+v; want none", "a", got)
			}
			if err := s.Remove(t.Context(), "c"); !errors.Is(err, connectors.ErrNotFound) {
				t.Errorf("Remove(%q) of an absent connector = %v; want %v", "c", err, connectors.ErrNotFound)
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

// add keeps c in s.
func add(t *testing.T, s Stores, c connectors.Connector) {
	t.Helper()
	if err := s.Add(t.Context(), c); err != nil {
		t.Fatalf("Add(%q) = %v; want nil", c.Name, err)
	}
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
	if err := s.ReplaceTools(t.Context(), name, func([]connectors.Tool) []connectors.Tool { return tools }); err != nil {
		t.Fatalf("ReplaceTools(%q) = %v; want nil", name, err)
	}
}

// reorder replaces the two tools of the connector name in s by the same two, the second first, each with its state.
func reorder(t *testing.T, s Stores, name string) {
	t.Helper()
	if err := s.ReplaceTools(t.Context(), name, func(present []connectors.Tool) []connectors.Tool {
		return []connectors.Tool{tool(0, present[1].Name, present[1].State), tool(1, present[0].Name, present[0].State)}
	}); err != nil {
		t.Fatalf("ReplaceTools(%q) = %v; want nil", name, err)
	}
}

// readTools returns the tools of the connector name in s.
func readTools(t *testing.T, s Stores, name string) []connectors.Tool {
	t.Helper()
	got, err := s.Tools(t.Context(), name)
	if err != nil {
		t.Fatalf("Tools(%q) = %v; want nil", name, err)
	}
	return got
}

// setState sets the state of the tools of the connector name in s.
func setState(t *testing.T, s Stores, name string, st connectors.State, tools ...string) {
	t.Helper()
	if err := s.SetState(t.Context(), name, tools, st); err != nil {
		t.Fatalf("SetState(%q, %v, %v) = %v; want nil", name, tools, st, err)
	}
}
