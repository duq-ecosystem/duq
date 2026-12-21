// Package engine is the port of the model runtimes (A-11). It is shaped for an engine that keeps no session: every
// call carries the whole context. Each runtime is an adapter in a package below this one, listed in
// internal/engine/registry.
package engine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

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
	// ErrTimeout is the error of a step that took longer than Config.Timeout.
	ErrTimeout = errors.New("the model did not answer in time.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrNoUsage is the error of a step whose answer does not report its token counts.
	ErrNoUsage = errors.New("the engine reported no usage.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrUnreachable is the error of a step on an engine the core cannot reach.
	ErrUnreachable = errors.New("the engine is not reachable.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrToolRejected is the error of a step in which the model tried to use a tool the request did not offer.
	ErrToolRejected = errors.New("the model tried to use a tool Duq did not offer.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// ErrClosed is the error of a step on a closed engine.
	ErrClosed = errors.New("the engine is closed")
)

// Errors returns the errors a call of an engine ends with. ErrUnreachable is not one of them: it is the error of a
// client that did not reach the engine.
func Errors() []error {
	return []error{ErrSignedOut, ErrNoText, ErrCutOff, ErrRefused, ErrTimeout, ErrNoUsage, ErrToolRejected, ErrClosed}
}

// Request is one call of the model.
type Request struct {
	// System is the system text.
	System string
	// Summary is the summary of the conversation before Messages, or empty.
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
	// Usage is as the runtime reports for this call.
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

// Summary returns the block of a conversation's summary that an engine gives its model before the messages.
func Summary(text string) string {
	return "<conversation_summary>\n" + text + "\n</conversation_summary>"
}

// Engine gives the model a context and returns its next message. The caller never runs two calls at once.
type Engine interface {
	// Step gives the model the context and returns its next message.
	Step(ctx context.Context, req Request) (Reply, error)
	// Close stops the runtime.
	Close() error
}

// Credentials keeps what the sign-in of one engine handed to Duq.
type Credentials interface {
	// Load returns the kept secret and whether there is one.
	Load(ctx context.Context) (string, bool, error)
	// Save keeps secret in place of the kept one.
	Save(ctx context.Context, secret string) error
	// Remove removes the kept secret, so that the engine is signed out.
	Remove(ctx context.Context) error
}

// Config is what every adapter gets.
type Config struct {
	// Model is the runtime's identifier of the model.
	Model string
	// Command is the absolute path of the runtime's executable.
	Command string
	// Dir is the absolute path of the directory that holds everything the runtime stores.
	Dir string
	// Path is the value of PATH a runtime is started with.
	Path string
	// URL is the address of the model provider, for an adapter that calls one.
	URL string
	// Transport carries the calls to the model provider, for an adapter that calls one.
	Transport http.RoundTripper
	// Timeout is the longest a call may take.
	Timeout time.Duration
	// Log receives what the runtime reports outside its protocol.
	Log *slog.Logger
	// Credentials keeps what the sign-in handed to Duq, for an adapter that uses it.
	Credentials Credentials
}

// Dialogue is where a sign-in talks to the owner on Duq's own screen of the installation's terminal.
type Dialogue interface {
	// Ask asks the owner for a value and returns it without the spaces around it, never empty.
	Ask(ctx context.Context, question string) (string, error)
	// Check runs run, which works on the owner's last answer, while the owner is shown that it is being checked, then
	// shows the outcome; it returns run's error.
	Check(ctx context.Context, run func(ctx context.Context) error) error
}

// Terminal is the owner's terminal. A runtime whose sign-in is a dialogue of its own runs it there, on its own screen:
// Duq neither redraws it nor types into it.
type Terminal struct {
	// In is the terminal's input, which the runtime reads the owner's keys from.
	In *os.File
	// Out and Err are the terminal's output and error output.
	Out, Err io.Writer
}

// RefusalError is the error of a sign-in attempt whose key the provider refused. The owner is shown its text and a new
// attempt starts.
type RefusalError struct {
	Err error
}

func (r RefusalError) Error() string { return r.Err.Error() }

func (r RefusalError) Unwrap() error { return r.Err }

// Setup is what the installer needs to set the adapter's runtime up.
type Setup struct {
	// Description is one line that names the runtime and what the owner signs in with.
	Description string
	// URL is the address of the model provider the installer writes, or empty.
	URL string
	// Install is the shell command of the vendor's installer of the runtime; empty for an adapter without a runtime.
	Install string
	// Executable is the path of the installed executable, relative to the home directory; empty for an adapter
	// without a runtime.
	Executable string
}

// Adapter is one engine adapter.
type Adapter struct {
	// New returns the engine; the runtime starts with the first call.
	New func(Config) (Engine, error)
	// Login runs one attempt of the sign-in of the runtime: the runtime's own sign-in on the owner's terminal t, and
	// what Duq itself asks and checks in the dialogue d. An attempt whose key the provider refused ends with a RefusalError.
	Login func(ctx context.Context, cfg Config, d Dialogue, t Terminal) error
	// SignedIn reports whether the runtime is signed in.
	SignedIn func(ctx context.Context, cfg Config) (bool, error)
	// Credentials says whether the adapter keeps what its sign-in obtains in Config.Credentials.
	Credentials bool
	// Runtime says whether the adapter starts a vendor's program, the runtime, which runs in a container of its own.
	Runtime bool
	// Setup is what the installer needs.
	Setup Setup
}
