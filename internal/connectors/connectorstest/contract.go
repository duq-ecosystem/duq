// Package connectorstest holds the contract of the store of connectors as one suite of tests, and the store in memory
// that passes it. It is imported by tests only.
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
	t.Run("an added connector is read back, not connected", func(t *testing.T) { t.Parallel(); addedReadBack(t, open(t)) })
	t.Run("a connector without headers is read back without headers", func(t *testing.T) { t.Parallel(); noHeaders(t, open(t)) })
	t.Run("a taken name is refused and keeps the first connector", func(t *testing.T) { t.Parallel(); takenName(t, open(t)) })
	t.Run("the connectors are listed by name", func(t *testing.T) { t.Parallel(); listedByName(t, open(t)) })
	t.Run("set tools are read back by position and mark the connector connected", func(t *testing.T) { t.Parallel(); toolsReadBack(t, open(t)) })
	t.Run("a store keeps the states it is given", func(t *testing.T) { t.Parallel(); statesGiven(t, open(t)) })
	t.Run("a state set is read back for that tool only", func(t *testing.T) { t.Parallel(); stateSet(t, open(t)) })
	t.Run("a state set of an absent connector or tool is not found and changes nothing", func(t *testing.T) { t.Parallel(); stateOfTheAbsent(t, open(t)) })
	t.Run("a state set while the tools are replaced is not lost", func(t *testing.T) { t.Parallel(); stateDuringReplace(t, open(t)) })
	t.Run("a removed connector is gone with its tools, and a new one of its name has none", func(t *testing.T) { t.Parallel(); removed(t, open(t)) })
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
		t.Fatalf("Add(%q) returned %v", c.Name, err)
	}
}

// addedReadBack checks that an added connector is read back as it was given, not connected.
func addedReadBack(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	want := sample("a")
	want.Connected = true
	add(t, s, want)

	got, err := s.Get(t.Context(), "a")

	want.Connected = false
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Get returned %+v, %v; want %+v", got, err, want)
	}
	if _, err := s.Get(t.Context(), "b"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("Get of an absent connector returned %v, want ErrNotFound", err)
	}
}

// takenName checks that adding a connector of a taken name fails with ErrExists and changes nothing.
func takenName(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	first := sample("a")
	add(t, s, first)
	second := sample("a")
	second.Title = "Another"

	err := s.Add(t.Context(), second)

	if !errors.Is(err, connectors.ErrExists) {
		t.Fatalf("Add of a taken name returned %v, want ErrExists", err)
	}
	if got, err := s.Get(t.Context(), "a"); err != nil || got.Title != first.Title {
		t.Fatalf("Get returned %+v, %v; want the first connector", got, err)
	}
}

// listedByName checks that List returns every connector ordered by name.
func listedByName(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	if got, err := s.List(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("List of an empty store returned %+v, %v; want none", got, err)
	}
	for _, name := range []string{"b", "c", "a"} {
		add(t, s, sample(name))
	}

	got, err := s.List(t.Context())

	want := []connectors.Connector{sample("a"), sample("b"), sample("c")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("List returned %+v, %v; want %+v", got, err, want)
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
		t.Fatalf("ReplaceTools(%q) returned %v", name, err)
	}
}

// readTools returns the tools of the connector name in s.
func readTools(t *testing.T, s Stores, name string) []connectors.Tool {
	t.Helper()
	got, err := s.Tools(t.Context(), name)
	if err != nil {
		t.Fatalf("Tools(%q) returned %v", name, err)
	}
	return got
}

// toolsReadBack checks that the set tools are read back by position, replace the earlier ones, and mark the
// connector connected.
func toolsReadBack(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	add(t, s, sample("a"))
	add(t, s, sample("b"))
	setTools(t, s, "a", tool(0, "old", connectors.Free))

	setTools(t, s, "a", tool(1, "y", connectors.Free), tool(0, "x", connectors.Asks))

	want := []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Free)}
	if got := readTools(t, s, "a"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
	if got := readTools(t, s, "b"); len(got) != 0 {
		t.Fatalf("Tools of a connector without tools returned %+v, want none", got)
	}
	if got, err := s.Get(t.Context(), "a"); err != nil || !got.Connected {
		t.Fatalf("Get returned %+v, %v; want the connector connected", got, err)
	}
	if err := s.ReplaceTools(t.Context(), "c", func([]connectors.Tool) []connectors.Tool { return nil }); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("ReplaceTools of an absent connector returned %v, want ErrNotFound", err)
	}
	if _, err := s.Tools(t.Context(), "c"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("Tools of an absent connector returned %v, want ErrNotFound", err)
	}
}

// setState sets the state of the tools of the connector name in s.
func setState(t *testing.T, s Stores, name string, st connectors.State, tools ...string) {
	t.Helper()
	if err := s.SetState(t.Context(), name, tools, st); err != nil {
		t.Fatalf("SetState(%q) returned %v", name, err)
	}
}

// stateSet checks that SetState changes the state of the tools it names only.
func stateSet(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	add(t, s, sample("a"))
	add(t, s, sample("b"))
	setTools(t, s, "a", tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks), tool(2, "z", connectors.Asks))
	setTools(t, s, "b", tool(0, "x", connectors.Asks))

	setState(t, s, "a", connectors.Off, "x", "z")

	want := []connectors.Tool{tool(0, "x", connectors.Off), tool(1, "y", connectors.Asks), tool(2, "z", connectors.Off)}
	if got := readTools(t, s, "a"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
	if got := readTools(t, s, "b"); !reflect.DeepEqual(got, []connectors.Tool{tool(0, "x", connectors.Asks)}) {
		t.Fatalf("Tools of another connector returned %+v, want it unchanged", got)
	}
}

// stateOfTheAbsent checks that SetState of an absent connector, or of a tool the connector does not have, is
// ErrNotFound and changes no state.
func stateOfTheAbsent(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	add(t, s, sample("a"))
	setTools(t, s, "a", tool(0, "x", connectors.Asks))

	absent := s.SetState(t.Context(), "b", []string{"x"}, connectors.Free)
	unknown := s.SetState(t.Context(), "a", []string{"x", "w"}, connectors.Free)

	if !errors.Is(absent, connectors.ErrNotFound) || !errors.Is(unknown, connectors.ErrNotFound) {
		t.Fatalf("SetState of an absent connector and of an absent tool returned %v and %v, want ErrNotFound", absent, unknown)
	}
	if got := readTools(t, s, "a"); !reflect.DeepEqual(got, []connectors.Tool{tool(0, "x", connectors.Asks)}) {
		t.Fatalf("Tools returned %+v, want x still asks", got)
	}
}

// statesGiven checks that the replacement is given the kept tools and that the store keeps the states the
// replacement returns, whatever states were kept.
func statesGiven(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	add(t, s, sample("a"))
	setTools(t, s, "a", tool(0, "x", connectors.Free), tool(1, "y", connectors.Off))
	var given []connectors.Tool

	err := s.ReplaceTools(t.Context(), "a", func(present []connectors.Tool) []connectors.Tool {
		given = present
		return []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks)}
	})

	if want := []connectors.Tool{tool(0, "x", connectors.Free), tool(1, "y", connectors.Off)}; err != nil || !reflect.DeepEqual(given, want) {
		t.Fatalf("ReplaceTools returned %v and gave %+v, want %+v", err, given, want)
	}
	if got, want := readTools(t, s, "a"), []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
}

// stateDuringReplace checks that a state set while the replacement runs lands after it, on the tool the
// replacement returned.
func stateDuringReplace(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	add(t, s, sample("a"))
	setTools(t, s, "a", tool(0, "a", connectors.Asks), tool(1, "b", connectors.Asks))
	set := make(chan error, 1)

	err := s.ReplaceTools(t.Context(), "a", func(present []connectors.Tool) []connectors.Tool {
		go func() { set <- s.SetState(t.Context(), "a", []string{"a"}, connectors.Free) }()
		return []connectors.Tool{tool(0, "b", present[1].State), tool(1, "a", present[0].State)}
	})

	if err := errors.Join(err, <-set); err != nil {
		t.Fatalf("ReplaceTools and SetState returned %v", err)
	}
	if got, want := readTools(t, s, "a"), []connectors.Tool{tool(0, "b", connectors.Asks), tool(1, "a", connectors.Free)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
}

// removed checks that Remove deletes the connector and its tools and leaves the others.
func removed(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	add(t, s, sample("a"))
	add(t, s, sample("b"))
	setTools(t, s, "a", tool(0, "x", connectors.Free))

	if err := s.Remove(t.Context(), "a"); err != nil {
		t.Fatalf("Remove returned %v", err)
	}

	if _, err := s.Get(t.Context(), "a"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("Get of a removed connector returned %v, want ErrNotFound", err)
	}
	if got, err := s.List(t.Context()); err != nil || !reflect.DeepEqual(got, []connectors.Connector{sample("b")}) {
		t.Fatalf("List returned %+v, %v; want only b", got, err)
	}
	add(t, s, sample("a"))
	if got := readTools(t, s, "a"); len(got) != 0 {
		t.Fatalf("Tools of a connector added again returned %+v, want none", got)
	}
	if err := s.Remove(t.Context(), "c"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("Remove of an absent connector returned %v, want ErrNotFound", err)
	}
}

// noHeaders checks that a connector that declares no header is read back with none.
func noHeaders(t *testing.T, s Stores) { //nolint:thelper // a scenario fails at its own line.
	want := sample("a")
	want.Headers = nil
	add(t, s, want)

	got, err := s.Get(t.Context(), "a")

	if err != nil || len(got.Headers) != 0 {
		t.Fatalf("Get returned %+v, %v; want no headers", got, err)
	}
}
