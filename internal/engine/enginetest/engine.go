// Package enginetest holds an engine, a sign-in dialogue and a keeper of a sign-in in memory. It is imported by tests
// only.
package enginetest

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Step is what an Engine does for one call.
type Step func(ctx context.Context, req engine.Request) (engine.Reply, error)

// Engine is an engine in memory: it records every request and answers it by its step.
type Engine struct {
	step     Step
	mu       sync.Mutex
	requests []engine.Request
}

// New returns the engine whose calls step answers.
func New(step Step) *Engine {
	return &Engine{step: step}
}

// Answer returns the step that answers every call with the text, of one input and one output token.
func Answer(text string) Step {
	return func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, text), Usage: dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}
}

// Step records the request and answers it by the engine's step.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	e.mu.Lock()
	e.requests = append(e.requests, req)
	e.mu.Unlock()
	return e.step(ctx, req)
}

// Close does nothing.
func (*Engine) Close() error { return nil }

// Requests returns every request, in order.
func (e *Engine) Requests() []engine.Request {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.requests)
}

// ErrNoAnswer ends a question of a Dialogue whose answers are all refused.
var ErrNoAnswer = errors.New("enginetest: the dialogue has no answer left")

// Dialogue is a sign-in dialogue in which the owner gives the answers in order. It records the questions, each as
// often as it was answered, the refusals it was shown and the errors of the checks it ran.
type Dialogue struct {
	Answers []string
	Asked   []string
	Refused []string
	Checked []error
}

// Ask answers the question with the next answers until check accepts one, and records each refusal. A question
// whose answers are all refused ends with ErrNoAnswer.
func (d *Dialogue) Ask(ctx context.Context, question string, check func(context.Context, string) (string, error)) error {
	for len(d.Answers) > 0 {
		d.Asked = append(d.Asked, question)
		answer := d.Answers[0]
		d.Answers = d.Answers[1:]
		refusal, err := check(ctx, answer)
		if err != nil || refusal == "" {
			return err
		}
		d.Refused = append(d.Refused, refusal)
	}
	return ErrNoAnswer
}

// Check runs run and records its error.
func (d *Dialogue) Check(ctx context.Context, run func(context.Context) error) error {
	err := run(ctx)
	d.Checked = append(d.Checked, err)
	return err
}

// Credentials keeps a secret in memory.
type Credentials struct {
	mu     sync.Mutex
	secret string
	kept   bool
}

// Kept returns the keeper of the secret.
func Kept(secret string) *Credentials {
	return &Credentials{secret: secret, kept: true}
}

// Load returns the kept secret and whether there is one.
func (c *Credentials) Load(context.Context) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secret, c.kept, nil
}

// Save keeps the secret.
func (c *Credentials) Save(_ context.Context, secret string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.secret, c.kept = secret, true
	return nil
}

// Remove forgets the secret.
func (c *Credentials) Remove(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.secret, c.kept = "", false
	return nil
}
