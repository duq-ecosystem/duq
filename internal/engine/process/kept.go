package process

import (
	"context"
	"errors"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Runtime is a started runtime of a vendor, as its adapter keeps it.
type Runtime interface {
	comparable
	// Process returns the runtime's process.
	Process() *Process
}

// Answer is the model's answer of a step as its runtime reported it, without the step's tool parts.
type Answer struct {
	// Reasoning is the model's thinking, empty when it did not think.
	Reasoning string
	Text      string
	Usage     dialog.Usage
	// Session is the runtime's session of the answer.
	Session string
}

// Kept is what an adapter of a vendor's runtime is built on: the runtime kept between steps, started again when it has
// exited or does not serve a step, and the bridge that offers a step's tools to it.
type Kept[R Runtime] struct {
	timeout time.Duration
	bridge  *mcpbridge.Bridge
	runtime R
	closed  bool
}

// NewKept returns the frame of the configuration that offers a step's tools through bridge, with no runtime started.
func NewKept[R Runtime](cfg adapter.Config, bridge *mcpbridge.Bridge) *Kept[R] {
	return &Kept[R]{timeout: cfg.Timeout, bridge: bridge}
}

// Run runs run within the timeout, with the tools of provider offered to the runtime, and returns the reply of its
// answer with the tool parts its calls recorded. A step that fails once the time limit or ctx has ended stops the
// runtime, so that the next step starts another; an error the provider returned fails the step. A closed engine runs
// no step.
func (k *Kept[R]) Run(ctx context.Context, provider tools.Provider, run func(context.Context, mcpbridge.Offer) (Answer, error)) (engine.Reply, error) {
	if k.closed {
		return engine.Reply{}, engine.ErrClosed
	}
	return step.Timed(ctx, k.timeout, func(ctx context.Context) (engine.Reply, error) {
		offer, err := k.bridge.Offer(ctx, provider)
		if err != nil {
			return engine.Reply{}, err
		}
		answer, err := run(ctx, offer)
		parts, failed := k.bridge.Taken()
		if err := errors.Join(failed, err); err != nil {
			return engine.Reply{}, err
		}
		return engine.Reply{
			Message: engine.Message(answer.Reasoning != "", answer.Reasoning, answer.Text, parts...),
			Usage:   answer.Usage,
			Session: answer.Session,
		}, nil
	}, k.Stop)
}

// Running returns the kept runtime when it runs and serves reports that it serves the step; otherwise it stops it and
// keeps the runtime start returns.
func (k *Kept[R]) Running(serves func(R) bool, start func() (R, error)) (R, error) {
	var none R
	if k.runtime != none && k.runtime.Process().Running() && serves(k.runtime) {
		return k.runtime, nil
	}
	if err := k.Stop(); err != nil {
		return none, err
	}
	started, err := start()
	if err != nil {
		return none, err
	}
	k.runtime = started
	return started, nil
}

// Stop kills the kept runtime, if there is one, and waits for it to exit.
func (k *Kept[R]) Stop() error {
	var none R
	if k.runtime == none {
		return nil
	}
	p := k.runtime.Process()
	k.runtime = none
	return p.Stop()
}

// Close stops the kept runtime and the bridge; a closed engine runs no step.
func (k *Kept[R]) Close() error {
	k.closed = true
	return errors.Join(k.Stop(), k.bridge.Close())
}
