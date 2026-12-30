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
	ErrSignedOut = errors.New("the engine is signed out; run the install command on the server again.")
	// ErrNoText is the error of a step whose answer has no text.
	ErrNoText = errors.New("the engine returned no text.")
	// ErrCutOff is the error of a step whose answer the model did not finish.
	ErrCutOff = errors.New("the model's answer was cut off at its length limit.")
	// ErrRefused is the error of a step the model refused to answer.
	ErrRefused = errors.New("the model refused to answer.")
	// ErrTimeout is the error of a step that took longer than the timeout of its adapter.Config.
	ErrTimeout = errors.New("the model did not answer in time.")
	// ErrNoUsage is the error of a step whose answer does not report its token counts.
	ErrNoUsage = errors.New("the engine reported no usage.")
	// ErrUnreachable is the error of a step cut because the engine went out of the core's reach while it ran, as when
	// its service is stopped: no failure of the runtime, and the step is to be taken again.
	ErrUnreachable = errors.New("the engine is not reachable.")
	// ErrMediaUnsupported is the error of a step whose request carried image or media input that the model provider rejected.
	ErrMediaUnsupported = errors.New("the model provider rejected image or media input.")
)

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
	// Tools, when set, offers the request's tools through the core's approval gate. Multiple tool calls of a step may
	// call it concurrently, while Reply.Message records their parts in the order the model made the calls.
	Tools tools.Provider
	// Joining, when set, gives the owner's messages that arrive while the step runs, in their order. An engine receives
	// from it when it can pass a message on, and must not wait for it. It is closed when no more will come.
	Joining <-chan dialog.Message
	// Waiting, when set, is called once, on the goroutine that called Step, when the engine has not been in reach for
	// the bound of its adapter; the step goes on waiting. An engine without a service never calls it.
	Waiting func()
}

// Reply is the outcome of one call.
type Reply struct {
	// Message has the role assistant: a reasoning part when the model thought, then the tool parts of the step in the
	// order they ran, each call followed by its response, then a text part: the text of the last model call, after the
	// answers that a message of Request.Joining continued, an empty line between them.
	Message dialog.Message
	// Usage is the token counts of this call: InputTokens is the whole input, its cache reads included, so that the
	// input and output tokens together are the size of the context.
	Usage dialog.Usage
	// Session is the session to name in the next call; empty for an engine without sessions.
	Session string
	// Joined is how many of the messages of Request.Joining, from the first on, the model read before it ended the step.
	// One the engine received and the model did not read is not counted.
	Joined int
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

// Stopped returns the error of a step that failed with failed: the error of ctx when ctx has ended, and failed
// otherwise. It is the one place that tells a step its caller stopped from a step that failed.
func Stopped(ctx context.Context, failed error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return failed
}

// Engine gives the model a context and returns its next message. The caller never runs two calls at once, and none
// after Close.
type Engine interface {
	// Step gives the model the context and returns its next message. A step that fails once ctx has ended returns
	// the error of ctx, as Stopped tells it: by that error its caller knows the step it stopped from one that failed.
	Step(ctx context.Context, req Request) (Reply, error)
	// Close stops what the engine holds: its runtime, or its connection.
	Close() error
}
