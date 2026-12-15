// Package engine is the port of the model runtimes (A-11). It is shaped for an engine that keeps no session: every
// call carries the whole context. Each runtime is an adapter in a package below this one, listed in
// internal/engine/registry.
package engine

import (
	"context"
	"io"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// Request is one call of the model.
type Request struct {
	// System is the system text.
	System string
	// Messages is the context, oldest first; the last message is a user message.
	Messages []dialog.Message
	// Session is the runtime session that produced the last assistant message, or empty.
	Session string
}

// Reply is the outcome of one call.
type Reply struct {
	// Message has the role assistant: a reasoning part when the model thought, then a text part.
	Message dialog.Message
	// Usage is as the runtime reports for this call.
	Usage dialog.Usage
	// Session is the session to name in the next call; empty for an engine without sessions.
	Session string
}

// Engine gives the model a context and returns its next message. The caller never runs two calls at once.
type Engine interface {
	// Step gives the model the context and returns its next message.
	Step(ctx context.Context, req Request) (Reply, error)
	// Close stops the runtime.
	Close() error
}

// Config is what every adapter gets.
type Config struct {
	// Model is the runtime's identifier of the model.
	Model string
	// Command is the absolute path of the runtime's executable.
	Command string
	// Dir is the absolute path of the directory that holds everything the runtime stores.
	Dir string
	// Log receives what the runtime reports outside its protocol.
	Log *slog.Logger
}

// Stdio is the terminal a sign-in talks to.
type Stdio struct {
	In       io.Reader
	Out, Err io.Writer
}

// Adapter is one engine adapter.
type Adapter struct {
	// New returns the engine; the runtime starts with the first call.
	New func(Config) (Engine, error)
	// Login runs the sign-in of the runtime on the terminal of stdio.
	Login func(ctx context.Context, cfg Config, stdio Stdio) error
}
