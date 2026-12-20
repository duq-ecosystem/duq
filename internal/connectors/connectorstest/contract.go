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

// Contract runs the contract of the store of connectors against the stores open returns, a new empty one for each
// test.
func Contract(t *testing.T, open func(t *testing.T) connectors.Store) {
	tests := []struct {
		name string
		run  func(t *testing.T, s connectors.Store)
	}{
		{"an added connector is read back, not connected", addedReadBack},
		{"a connector without headers is read back without headers", noHeaders},
		{"a taken name is refused and keeps the first connector", takenName},
		{"the connectors are listed by name", listedByName},
		{"set tools are read back by position and mark the connector connected", toolsReadBack},
		{"a state set is read back for the tools named only", stateSet},
		{"set tools keep the state of an unchanged tool, and a new or changed one takes the given state", stateKept},
		{"set tools keep a changed tool that is off off", offKept},
		{"set tools keep a tool that is off when it leaves, after the others, and when it returns", offNeverRemoved},
		{"a removed connector is gone with its tools, and a new one of its name has none", removed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			test.run(t, open(t))
		})
	}
}

// sample returns a connector named name with two headers.
func sample(name string) connectors.Connector {
	return connectors.Connector{
		Name: name, Title: "Title of " + name, URL: "https://" + name + ".example/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{
			{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
			{Name: "X-Region", Description: "The region"},
		},
	}
}

// add keeps c in s.
func add(t *testing.T, s connectors.Store, c connectors.Connector) {
	t.Helper()
	if err := s.Add(t.Context(), c); err != nil {
		t.Fatalf("Add(%q) returned %v", c.Name, err)
	}
}

// addedReadBack checks that an added connector is read back as it was given, not connected.
func addedReadBack(t *testing.T, s connectors.Store) {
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
func takenName(t *testing.T, s connectors.Store) {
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
func listedByName(t *testing.T, s connectors.Store) {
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

// setTools replaces the tools of the connector name in s.
func setTools(t *testing.T, s connectors.Store, name string, tools ...connectors.Tool) {
	t.Helper()
	if err := s.SetTools(t.Context(), name, tools); err != nil {
		t.Fatalf("SetTools(%q) returned %v", name, err)
	}
}

// readTools returns the tools of the connector name in s.
func readTools(t *testing.T, s connectors.Store, name string) []connectors.Tool {
	t.Helper()
	got, err := s.Tools(t.Context(), name)
	if err != nil {
		t.Fatalf("Tools(%q) returned %v", name, err)
	}
	return got
}

// toolsReadBack checks that the set tools are read back by position, replace the earlier ones, and mark the
// connector connected.
func toolsReadBack(t *testing.T, s connectors.Store) {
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
	if err := s.SetTools(t.Context(), "c", nil); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("SetTools of an absent connector returned %v, want ErrNotFound", err)
	}
	if _, err := s.Tools(t.Context(), "c"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("Tools of an absent connector returned %v, want ErrNotFound", err)
	}
}

// stateSet checks that SetState changes the state of the one tool it names.
func stateSet(t *testing.T, s connectors.Store) {
	add(t, s, sample("a"))
	add(t, s, sample("b"))
	setTools(t, s, "a", tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks))
	setTools(t, s, "b", tool(0, "x", connectors.Asks))

	if err := s.SetState(t.Context(), "a", []string{"y"}, connectors.Off); err != nil {
		t.Fatalf("SetState returned %v", err)
	}

	want := []connectors.Tool{tool(0, "x", connectors.Asks), tool(1, "y", connectors.Off)}
	if got := readTools(t, s, "a"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
	if got := readTools(t, s, "b"); !reflect.DeepEqual(got, []connectors.Tool{tool(0, "x", connectors.Asks)}) {
		t.Fatalf("Tools of another connector returned %+v, want it unchanged", got)
	}
	if err := s.SetState(t.Context(), "a", []string{"z"}, connectors.Free); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("SetState of an absent tool returned %v, want ErrNotFound", err)
	}
	if err := s.SetState(t.Context(), "c", []string{"x"}, connectors.Free); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("SetState of an absent connector returned %v, want ErrNotFound", err)
	}
}

// stateKept checks that SetTools keeps the state of a tool whose name, description and schema are unchanged, at its
// new position, and gives a new or changed tool the state it is given.
func stateKept(t *testing.T, s connectors.Store) {
	add(t, s, sample("a"))
	setTools(t, s, "a", tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks), tool(2, "z", connectors.Asks))
	if err := s.SetState(t.Context(), "a", []string{"x", "y"}, connectors.Free); err != nil {
		t.Fatalf("SetState returned %v", err)
	}
	changed := tool(0, "y", connectors.Asks)
	changed.Description = "Does y better"

	setTools(t, s, "a", changed, tool(1, "w", connectors.Asks), tool(2, "x", connectors.Asks))

	want := []connectors.Tool{changed, tool(1, "w", connectors.Asks), tool(2, "x", connectors.Free)}
	if got := readTools(t, s, "a"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
}

// removed checks that Remove deletes the connector and its tools and leaves the others.
func removed(t *testing.T, s connectors.Store) {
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
func noHeaders(t *testing.T, s connectors.Store) {
	want := sample("a")
	want.Headers = nil
	add(t, s, want)

	got, err := s.Get(t.Context(), "a")

	if err != nil || len(got.Headers) != 0 {
		t.Fatalf("Get returned %+v, %v; want no headers", got, err)
	}
}

// offKept checks that SetTools keeps off a changed tool that is off, and gives the state it is given to a changed
// tool that is free.
func offKept(t *testing.T, s connectors.Store) {
	add(t, s, sample("a"))
	setTools(t, s, "a", tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks))
	if err := s.SetState(t.Context(), "a", []string{"x"}, connectors.Off); err != nil {
		t.Fatalf("SetState returned %v", err)
	}
	if err := s.SetState(t.Context(), "a", []string{"y"}, connectors.Free); err != nil {
		t.Fatalf("SetState returned %v", err)
	}
	x, y := tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks)
	x.Description, y.Description = "Does x better", "Does y better"

	setTools(t, s, "a", x, y)

	x.State = connectors.Off
	if got, want := readTools(t, s, "a"), []connectors.Tool{x, y}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %+v, want %+v", got, want)
	}
}

// offNeverRemoved checks that SetTools keeps a tool that is off when the new tools leave it out, after them, and
// keeps it off when it returns.
func offNeverRemoved(t *testing.T, s connectors.Store) {
	add(t, s, sample("a"))
	setTools(t, s, "a", tool(0, "x", connectors.Asks), tool(1, "y", connectors.Asks), tool(2, "z", connectors.Asks))
	if err := s.SetState(t.Context(), "a", []string{"x"}, connectors.Off); err != nil {
		t.Fatalf("SetState returned %v", err)
	}

	setTools(t, s, "a", tool(0, "y", connectors.Asks))
	setTools(t, s, "a", tool(0, "w", connectors.Asks), tool(1, "y", connectors.Asks))

	x := tool(2, "x", connectors.Off)
	if got, want := readTools(t, s, "a"), []connectors.Tool{tool(0, "w", connectors.Asks), tool(1, "y", connectors.Asks), x}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after x left the tools are %+v, want %+v", got, want)
	}
	back := tool(0, "x", connectors.Asks)
	back.Description = "Does x better"

	setTools(t, s, "a", back, tool(1, "y", connectors.Asks))

	back.State = connectors.Off
	if got, want := readTools(t, s, "a"), []connectors.Tool{back, tool(1, "y", connectors.Asks)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after x returned the tools are %+v, want %+v", got, want)
	}
}
