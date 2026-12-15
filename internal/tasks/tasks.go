// Package tasks is the port of tasks handed to systems with their own agents (A-17). It has no adapter yet.
package tasks

import "context"

// Delegate hands tasks to remote agents.
type Delegate interface {
	// Send hands a task to the remote agent and returns the task's identifier. The outcome arrives as an input.
	Send(ctx context.Context, agent, text string) (id string, err error)
	// Cancel asks the remote agent to stop the task.
	Cancel(ctx context.Context, id string) error
}
