// Package engine is the port of the model runtimes (A-11). It is shaped for an engine that keeps no session: every
// call carries the whole context. Each runtime is an adapter in a package below this one, declared as
// internal/engine/adapter says and listed in internal/engine/registry.
package engine

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The errors every adapter returns the same way. Their texts are shown to the owner as sentences, so they end with a
// period.
var (
	// ErrSignedOut is the error of a step on an engine that is not signed in.
	ErrSignedOut = errors.New("the engine is signed out; run the install command on the server again.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrNoText is the error of a step whose answer has no text.
	ErrNoText = errors.New("the engine returned no text.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrCutOff is the error of a step whose answer the model did not finish.
	ErrCutOff = errors.New("the model's answer was cut off at its length limit.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrRefused is the error of a step the model refused to answer.
	ErrRefused = errors.New("the model refused to answer.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrTimeout is the error of a step that took longer than the timeout of its adapter.Config.
	ErrTimeout = errors.New("the model did not answer in time.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrNoUsage is the error of a step whose answer does not report its token counts.
	ErrNoUsage = errors.New("the engine reported no usage.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrUnreachable is the error of a step on an engine the core cannot reach.
	ErrUnreachable = errors.New("the engine is not reachable.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrToolRejected is the error of a step in which the model tried to use a tool the request did not offer.
	ErrToolRejected = errors.New("the model tried to use a tool Duq did not offer.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
)

// ErrClosed is the error of a step on a closed engine. No caller steps after Close, so the owner is never shown it.
var ErrClosed = errors.New("the engine is closed")

// Request is one call of the model.
type Request struct {
	// System is the system text.
	System string
	// Summary is the block of the conversation's summary given to the model before Messages, or empty.
	Summary string
	// Messages is the context, oldest first; the last message is a user message.
	Messages []dialog.Message
	// Session is the runtime session that produced the last assistant message, or empty.
	Session string
	// Watch, when set, receives the model's message as it stands each time the runtime reports progress: a reasoning
	// part with the reasoning so far once the model has started to think, then a text part with the text so far as the
	// Reply would hold it if the call ended there. It is called in order, never after Step has returned, and must not
	// block.
	Watch func(dialog.Message)
	// Tools, when set, offers the request's tools through the core's approval gate.
	Tools tools.Provider
}

// Reply is the outcome of one call.
type Reply struct {
	// Message has the role assistant: a reasoning part when the model thought, then the tool parts of the step in the
	// order they ran, each call followed by its response, then a text part.
	Message dialog.Message
	// Usage is the token counts of this call: InputTokens is the whole input, its cache reads included, so that the
	// input and output tokens together are the size of the context.
	Usage dialog.Usage
	// Session is the session to name in the next call; empty for an engine without sessions.
	Session string
}

// Message returns the model's message: a reasoning part when it thought, then the tool parts of the step, then a text
// part when text is not empty.
func Message(thought bool, reasoning, text string, toolParts ...dialog.Part) dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if thought {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: reasoning})
	}
	m.Parts = append(m.Parts, toolParts...)
	if text != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	return m
}

// Engine gives the model a context and returns its next message. The caller never runs two calls at once.
type Engine interface {
	// Step gives the model the context and returns its next message.
	Step(ctx context.Context, req Request) (Reply, error)
	// Close stops the runtime.
	Close() error
}
