// Package commandtest holds a command in memory that records its calls. It is imported by tests only.
package commandtest

import (
	"context"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/command"
)

// Called is one call of a command: its identifier, its words and whether it was already begun before a restart.
type Called struct {
	ID    string
	Words []string
	Again bool
}

// Command is a command in memory: it records every call and answers it with its reply, or fails with its error.
type Command struct {
	name  string
	reply command.Reply
	err   error
	mu    sync.Mutex
	calls []Called
}

// New returns the command of the name that answers every call with the reply, or fails with err when it is not nil.
func New(name string, reply command.Reply, err error) *Command {
	return &Command{name: name, reply: reply, err: err}
}

// Name returns the name of the command.
func (c *Command) Name() string { return c.name }

// Description returns "the command <name>".
func (c *Command) Description() string { return "the command " + c.name }

// Run records the call and answers it.
func (c *Command) Run(ctx context.Context, call command.Call) error {
	c.mu.Lock()
	c.calls = append(c.calls, Called{ID: call.ID, Words: call.Words, Again: call.Again})
	c.mu.Unlock()
	if c.err != nil {
		return c.err
	}
	call.Reply(ctx, c.reply)
	return nil
}

// Calls returns every call, in order.
func (c *Command) Calls() []Called {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}
