package process

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/step"
)

// Runtime is a started runtime of a vendor, as its adapter keeps it.
type Runtime interface {
	comparable
	// Process returns the runtime's process.
	Process() *Process
}

// Answer is what the runtime reported of a step besides what the model wrote.
type Answer struct {
	Usage dialog.Usage
	// Session is the runtime's session of the answer.
	Session string
	// Joined is how many of the messages of the request's Joining the model read.
	Joined int
}

// Kept is what an adapter of a vendor's runtime is built on: its configuration, the runtime kept between steps,
// started again when it has exited or does not serve a step, and the bridge that offers a step's tools to it.
type Kept[R Runtime] struct {
	// Config is the adapter's configuration.
	Config adapter.Config
	// Start starts a command of the runtime: process.Start, or in a test the test's process.
	Start   func(*exec.Cmd, *slog.Logger) (*Process, error)
	bridge  *mcpbridge.Bridge
	runtime R
}

// NewKept returns the frame of the configuration whose bridge listen serves, with no runtime started, for a runtime that
// gives the model a tool's result of at most resultBytes whole.
func NewKept[R Runtime](cfg adapter.Config, listen mcpbridge.Listen, resultBytes int) *Kept[R] {
	return &Kept[R]{Config: cfg, Start: Start, bridge: mcpbridge.New(cfg.Log, listen, resultBytes)}
}

// Run runs run within the timeout, with the tools of the request offered to the runtime and what the model writes
// reported to the request's watcher, and returns the reply of what the model wrote, with the tool parts the calls of the
// step recorded. An error the provider returns for a call ends the step at once and is its error. A step that fails
// stops the runtime, which may hold the rest of it, so that the next step starts another.
func (k *Kept[R]) Run(ctx context.Context, req engine.Request, run func(context.Context, mcpbridge.Offer, *step.Written) (Answer, error)) (engine.Reply, error) {
	return step.Timed(ctx, k.Config.Timeout, func(ctx context.Context) (engine.Reply, error) {
		running, stop := context.WithCancel(ctx)
		defer stop()
		offer, err := k.bridge.Offer(ctx, req.Tools, stop)
		if err != nil {
			return engine.Reply{}, err
		}
		written := step.NewWritten(req.Watch)
		answer, err := run(running, offer, written)
		parts, failed := k.bridge.Taken()
		if failed != nil {
			return engine.Reply{Usage: answer.Usage}, failed
		}
		if err != nil {
			return engine.Reply{Usage: answer.Usage}, err
		}
		return engine.Reply{Message: written.Message(parts...), Usage: answer.Usage, Session: answer.Session, Joined: answer.Joined}, nil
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

// Close stops the kept runtime and the bridge.
func (k *Kept[R]) Close() error {
	return errors.Join(k.Stop(), k.bridge.Close())
}
