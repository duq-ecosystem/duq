// Package toolstest holds the in-memory tools provider and the contract of the port tools, for tests.
package toolstest

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Handler runs one tool call on a Memory provider.
type Handler func(ctx context.Context, arguments json.RawMessage) (tools.Result, error)

// Call records one call of a tool a Memory offers.
type Call struct {
	Name      string
	Arguments json.RawMessage
}

type entry struct {
	tool tools.Tool
	run  Handler
}

// Memory is an in-memory tools.Provider and tools.Source that records every call of a tool it offers.
type Memory struct {
	mu      sync.Mutex
	entries []entry
	groups  []tools.Group
	calls   []Call
}

var (
	_ tools.Provider = (*Memory)(nil)
	_ tools.Source   = (*Memory)(nil)
)

// New returns an empty in-memory tools provider.
func New() *Memory {
	return &Memory{}
}

// Add registers tool with handler run (or a no-op returning an empty result when run is nil). Calling Add again with
// the same tool name replaces its entry in place, keeping List order deterministic.
func (m *Memory) Add(tool tools.Tool, run Handler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := tool
	copied.InputSchema = bytes.Clone(tool.InputSchema)
	e := entry{tool: copied, run: run}
	if i := slices.IndexFunc(m.entries, func(cur entry) bool { return cur.tool.Name == tool.Name }); i >= 0 {
		m.entries[i] = e
		return
	}
	m.entries = append(m.entries, e)
}

// AddGroup registers a group of deferred tools. Calling AddGroup again with the same name replaces it in place.
func (m *Memory) AddGroup(g tools.Group) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := slices.IndexFunc(m.groups, func(cur tools.Group) bool { return cur.Name == g.Name }); i >= 0 {
		m.groups[i] = g
		return
	}
	m.groups = append(m.groups, g)
}

// AddGroupTool registers tool in the named group as a held tool whose calls are recorded in m.Calls.
func (m *Memory) AddGroupTool(group string, tool tools.Tool, run Handler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := tool
	copied.InputSchema = bytes.Clone(tool.InputSchema)
	e := entry{tool: copied, run: run}
	copied.Call = func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
		return m.call(ctx, e, arguments)
	}
	i := slices.IndexFunc(m.groups, func(cur tools.Group) bool { return cur.Name == group })
	if i < 0 {
		m.groups = append(m.groups, tools.Group{Name: group, Held: []tools.Tool{copied}})
		return
	}
	g := &m.groups[i]
	if j := slices.IndexFunc(g.Held, func(cur tools.Tool) bool { return cur.Name == copied.Name }); j >= 0 {
		g.Held[j] = copied
		return
	}
	g.Held = append(g.Held, copied)
}

// Groups returns the registered groups of deferred tools in insertion order.
func (m *Memory) Groups(ctx context.Context) ([]tools.Group, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]tools.Group, len(m.groups))
	for i, g := range m.groups {
		out[i] = g
		if g.Held != nil {
			out[i].Held = slices.Clone(g.Held)
		}
		if g.Read == nil && g.Held != nil {
			held := out[i].Held
			out[i].Read = func(context.Context) ([]tools.Tool, string, error) {
				return held, "", nil
			}
		}
	}
	return out, nil
}

// List returns copies of the registered tools in insertion order; the Call of each records the call and runs the
// tool's handler.
func (m *Memory) List(ctx context.Context) ([]tools.Tool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]tools.Tool, len(m.entries))
	for i, e := range m.entries {
		out[i] = e.tool
		out[i].InputSchema = bytes.Clone(e.tool.InputSchema)
		out[i].Call = func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
			return m.call(ctx, e, arguments)
		}
	}
	return out, nil
}

// Call runs the tool name as every provider of a function that lists does.
func (m *Memory) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	return tools.ProviderFunc(m.List).Call(ctx, name, arguments)
}

// call records the call of the tool of e and runs its handler.
func (m *Memory) call(ctx context.Context, e entry, arguments json.RawMessage) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	m.mu.Lock()
	m.calls = append(m.calls, Call{Name: e.tool.Name, Arguments: bytes.Clone(arguments)})
	m.mu.Unlock()
	if e.run == nil {
		return tools.Result{}, nil
	}
	return e.run(ctx, bytes.Clone(arguments))
}

// Calls returns a copy of all recorded Call invocations in order.
func (m *Memory) Calls() []Call {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Call, len(m.calls))
	for i, c := range m.calls {
		out[i] = Call{Name: c.Name, Arguments: bytes.Clone(c.Arguments)}
	}
	return out
}
