// Package engine is the only way the node talks to a model runtime (A-11). Each runtime is an adapter in a package
// below this one, listed in internal/engine/registry.
package engine

import (
	"context"
	"errors"
	"log/slog"
)

// EventKind tells what a chunk of progress is.
type EventKind int

// The kinds of Event.
const (
	// Thought is a chunk of the model's reasoning.
	Thought EventKind = iota + 1
	// Text is a chunk of the answer.
	Text
)

// Event is one chunk of progress of a turn.
type Event struct {
	Kind EventKind
	Text string
}

// ErrSessionLost reports that the runtime no longer has the session.
var ErrSessionLost = errors.New("session lost")

// Request is one turn.
type Request struct {
	// Session is the session to continue; empty starts a new one.
	Session string
	// Text is the message.
	Text string
	// System is the system text of the session. It is applied when the session is opened in the runtime.
	System string
	// Tools are the tool servers of the session; none means the session has no tools.
	Tools []ToolServer
}

// ToolServer is an MCP server (streamable HTTP) the runtime may call.
type ToolServer struct {
	// Name is the server's name inside the runtime.
	Name string
	URL  string
	// Secret, when not empty, is sent as "Authorization: Bearer <Secret>".
	Secret string
}

// NodeToolServer is the name of the node's own tool server.
const NodeToolServer = "duq"

// Engine runs turns in sessions of one model runtime.
type Engine interface {
	// Turn sends the request's text into its session and returns the session identifier and the whole answer. An
	// empty session starts a new one. newSession is set whenever the session was opened, also when the turn then
	// fails. emit is called for every chunk, in order, before Turn returns. Turns of different sessions may run at
	// the same time; the caller never runs two turns of one session at once.
	Turn(ctx context.Context, req Request, emit func(Event)) (newSession, answer string, err error)
	// Close stops the runtime.
	Close() error
}

// Config is what every adapter gets.
type Config struct {
	// Model is the runtime's identifier of the model.
	Model string
	// Dir is the absolute path of the directory the runtime works in.
	Dir string
	// Log receives what the runtime reports outside its protocol.
	Log *slog.Logger
}
