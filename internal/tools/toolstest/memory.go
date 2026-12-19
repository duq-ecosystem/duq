// Package toolstest holds the in-memory tools provider and the contract of the port tools, for tests.
package toolstest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Handler runs one tool call on a Memory provider.
type Handler func(ctx context.Context, arguments json.RawMessage) (tools.Result, error)

// Call records one invocation of Provider.Call.
type Call struct {
	Name      string
	Arguments json.RawMessage
}

type entry struct {
	tool tools.Tool
	run  Handler
}

// Memory is an in-memory tools.Provider that records every Call invocation.
type Memory struct {
	mu      sync.Mutex
	entries []entry
	calls   []Call
}

var _ tools.Provider = (*Memory)(nil)

// NewMemory returns an empty in-memory tools provider.
func NewMemory() *Memory {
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

// List returns copies of the registered tools in insertion order.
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
	}
	return out, nil
}

// Call records the invocation and runs the registered handler, or returns an IsError result if name is unknown.
func (m *Memory) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	m.mu.Lock()
	m.calls = append(m.calls, Call{Name: name, Arguments: bytes.Clone(arguments)})
	i := slices.IndexFunc(m.entries, func(cur entry) bool { return cur.tool.Name == name })
	var run Handler
	if i >= 0 {
		run = m.entries[i].run
	}
	m.mu.Unlock()
	if i < 0 {
		return tools.Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}, nil
	}
	if run == nil {
		return tools.Result{}, nil
	}
	return run(ctx, bytes.Clone(arguments))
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
