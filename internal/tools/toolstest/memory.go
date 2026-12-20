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

// Preparation prepares one tool call on a Memory provider before the owner's confirmation.
type Preparation func(ctx context.Context, arguments json.RawMessage) (tools.Prepared, error)

// Call records one invocation of Provider.Call, or of Preparer.CallPrepared when Prepared.
type Call struct {
	Name      string
	Arguments json.RawMessage
	Prepared  bool
}

type entry struct {
	tool    tools.Tool
	run     Handler
	prepare Preparation
}

// Memory is an in-memory tools.Provider and tools.Preparer that records every Call invocation.
type Memory struct {
	mu      sync.Mutex
	entries []entry
	calls   []Call
}

var (
	_ tools.Provider = (*Memory)(nil)
	_ tools.Preparer = (*Memory)(nil)
)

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

// SetPreparation has the tool name prepared by prepare.
func (m *Memory) SetPreparation(name string, prepare Preparation) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := slices.IndexFunc(m.entries, func(cur entry) bool { return cur.tool.Name == name }); i >= 0 {
		m.entries[i].prepare = prepare
	}
}

// Prepare runs the preparation of the tool name, or prepares its call with the arguments as given and the tool's
// description when it has none; an unknown tool is a refusal.
func (m *Memory) Prepare(ctx context.Context, name string, arguments json.RawMessage) (tools.Prepared, error) {
	m.mu.Lock()
	i := slices.IndexFunc(m.entries, func(cur entry) bool { return cur.tool.Name == name })
	var e entry
	if i >= 0 {
		e = m.entries[i]
	}
	m.mu.Unlock()
	switch {
	case i < 0:
		return tools.Prepared{}, tools.RefusalError{Text: fmt.Sprintf("unknown tool %q", name)}
	case e.prepare == nil:
		return tools.Prepared{Arguments: bytes.Clone(arguments), Card: e.tool.Description}, nil
	}
	return e.prepare(ctx, bytes.Clone(arguments))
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
	return m.call(ctx, Call{Name: name, Arguments: bytes.Clone(arguments)})
}

// CallPrepared records the invocation as prepared and runs the registered handler, as Call does.
func (m *Memory) CallPrepared(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	return m.call(ctx, Call{Name: name, Arguments: bytes.Clone(arguments), Prepared: true})
}

// call records the invocation c and runs the handler of its tool.
func (m *Memory) call(ctx context.Context, c Call) (tools.Result, error) {
	name, arguments := c.Name, c.Arguments
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	m.mu.Lock()
	m.calls = append(m.calls, c)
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
		out[i] = Call{Name: c.Name, Arguments: bytes.Clone(c.Arguments), Prepared: c.Prepared}
	}
	return out
}
