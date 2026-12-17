// Package engine is the port of the model runtimes (A-11). It is shaped for an engine that keeps no session: every
// call carries the whole context. Each runtime is an adapter in a package below this one, listed in
// internal/engine/registry.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// The errors every adapter returns the same way. Their texts are shown to the owner as sentences, so they end with a
// period.
var (
	// ErrSignedOut is the error of a step on an engine that is not signed in.
	ErrSignedOut = errors.New("the engine is signed out.") //nolint:staticcheck // ST1005: a sentence for the owner.
	// ErrNoText is the error of a step whose answer has no text.
	ErrNoText = errors.New("the engine returned no text.") //nolint:staticcheck // ST1005: a sentence for the owner.
	// ErrCutOff is the error of a step whose answer the model did not finish.
	ErrCutOff = errors.New("the model's answer was cut off at its length limit.") //nolint:staticcheck // ST1005: a sentence for the owner.
	// ErrRefused is the error of a step the model refused to answer.
	ErrRefused = errors.New("the model refused to answer.") //nolint:staticcheck // ST1005: a sentence for the owner.
	// ErrTimeout is the error of a step that took longer than Config.Timeout.
	ErrTimeout = errors.New("the model did not answer in time.") //nolint:staticcheck // ST1005: a sentence for the owner.
	// ErrNoUsage is the error of a step whose answer does not report its token counts.
	ErrNoUsage = errors.New("the engine reported no usage.") //nolint:staticcheck // ST1005: a sentence for the owner.
)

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
}

// Prompt returns the texts an engine with sessions gives its runtime for the request: one text per message after the
// last assistant message, preceded, in a fresh session, that is one that holds none of the earlier messages, by a
// summary block when there is a summary and a history block of the earlier messages when there are any.
func Prompt(req Request, fresh bool) []string {
	messages := req.Messages
	tail := len(messages)
	for tail > 0 && messages[tail-1].Role != dialog.Assistant {
		tail--
	}
	var out []string
	if fresh && req.Summary != "" {
		out = append(out, "<conversation_summary>\n"+req.Summary+"\n</conversation_summary>")
	}
	if fresh && tail > 0 {
		var h strings.Builder
		h.WriteString("<conversation_history>\n")
		for _, m := range messages[:tail] {
			fmt.Fprintf(&h, "<message role=%q>%s</message>\n", m.Role, m.Text())
		}
		h.WriteString("</conversation_history>")
		out = append(out, h.String())
	}
	for _, m := range messages[tail:] {
		out = append(out, m.Text())
	}
	return out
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

// Credentials keeps what the sign-in of one engine handed to Duq.
type Credentials interface {
	// Load returns the kept secret and whether there is one.
	Load(ctx context.Context) (string, bool, error)
	Save(ctx context.Context, secret string) error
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
	// URL is the address of the model provider, for an adapter that calls one.
	URL string
	// Timeout is the longest a call may take.
	Timeout time.Duration
	// SignInLinkTimeout is the longest a sign-in that reads its runtime's screen waits for the runtime's link.
	SignInLinkTimeout time.Duration
	// SignInOutcomeTimeout is the longest such a sign-in waits, after the owner's code is typed, for the runtime's
	// token or its refusal of the code.
	SignInOutcomeTimeout time.Duration
	// Log receives what the runtime reports outside its protocol.
	Log *slog.Logger
	// Credentials keeps what the sign-in handed to Duq, for an adapter that uses it.
	Credentials Credentials
}

// Dialogue is where a sign-in talks to the owner: the owner's default channel. Every adapter's sign-in is made of its
// steps.
type Dialogue interface {
	// Link shows the owner the link to open, after what the owner does with it.
	Link(ctx context.Context, prompt, link string) error
	// Ask asks the owner for a value and returns it without the spaces around it, never empty. The owner's message is
	// deleted as soon as it is taken.
	Ask(ctx context.Context, question string) (string, error)
}

// Question is one question a sign-in asked the owner.
type Question struct {
	ID    int64
	Asked time.Time
}

// Questions keeps the questions sign-ins asked the owner and when their answers were taken: the one place that says
// which messages of the owner are answers of a sign-in rather than conversation.
type Questions interface {
	// Open records a question asked now.
	Open(ctx context.Context) (Question, error)
	// Answer records that the answer of the question was taken now.
	Answer(ctx context.Context, id int64) error
	// CloseOpen records that every question without an answer was answered now: their sign-ins are gone.
	CloseOpen(ctx context.Context) error
	// Covers reports whether a message sent at t, a time in whole seconds, was sent while a question waited for its
	// answer.
	Covers(ctx context.Context, t time.Time) (bool, error)
}

// Outcome is how a sign-in stands after a step.
type Outcome int

// The outcomes of a step of a sign-in.
const (
	// OutcomeNone is a step of a sign-in that goes on.
	OutcomeNone Outcome = iota
	// OutcomeSignedIn is the step that signed the engine in.
	OutcomeSignedIn
	// OutcomeFailed is the step after which the sign-in cannot go on: the core stops.
	OutcomeFailed
)

// Step is one step of a sign-in as whoever follows it sees it.
type Step struct {
	Text    string
	Outcome Outcome
}

// Progress tells whoever follows a sign-in what it is doing.
type Progress interface {
	Report(ctx context.Context, step Step) error
}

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
	// Login runs one attempt of the sign-in of the runtime through the dialogue. An attempt that the runtime or the
	// provider refused ends with an error that says so.
	Login func(ctx context.Context, cfg Config, d Dialogue) error
	// SignedIn reports whether the runtime is signed in.
	SignedIn func(ctx context.Context, cfg Config) (bool, error)
	// Credentials says whether the adapter keeps what its sign-in obtains in Config.Credentials.
	Credentials bool
	// Setup is what the installer needs.
	Setup Setup
}
