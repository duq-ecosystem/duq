// Package agent is the application of the core: it moves every input into the journal, runs the turns one at a time
// in journal order, assembles the context of every model call from the journal, and delivers the answers. It reaches
// everything outside the core through ports only (A-2, A-3).
package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// errNoOwner stops the start of a core whose database has no owner.
var errNoOwner = errors.New("no owner is paired; run the install command on the server")

// errNotStarted is the error of Run and Tell called before Start has returned.
var errNotStarted = errors.New("agent: not started")

// Limits bound the context of a model call.
type Limits struct {
	// Tokens is the size of the context at which it is compacted.
	Tokens int64
	// KeepTurns is the number of latest turns a compaction leaves word for word.
	KeepTurns int
}

// Gate is the approval gate (A-12): the tools of one turn, whose calls with consequences it records as pending
// approvals, and the run of an approved call.
type Gate interface {
	ForTurn(rec approval.Recorder, nextID func() string) tools.Provider
	ExecuteApproved(ctx context.Context, p approval.Pending) (tools.Result, error)
}

// Version is the version the core runs and the notes of the versions up to it.
type Version struct {
	Name string
	// Notes returns the notes of every version after last up to Name, oldest first; with last empty, or with no
	// version after last up to Name, the note of Name alone.
	Notes func(last string) ([]Note, error)
}

// Note is what one version brought, told to a user.
type Note struct {
	Version string
	Text    string
}

// Parts are what the agent is built from.
type Parts struct {
	Log    *slog.Logger
	Engine engine.Engine
	Gate   Gate
	// Tools wraps the tools of a turn the gate gives before the model is given them.
	Tools    func(tools.Provider) tools.Provider
	Journal  journal.Journal
	Identity identity.Identity
	Limits   Limits
	Version  Version
	// DefaultChannel is the name of the channel of Channels the owner is greeted in and shown approvals in.
	DefaultChannel string
	// Commands are the commands of the core the agent runs; no two have one name.
	Commands []command.Command
	Channels []channel.Channel
}

// Agent is Duq: it builds its parts, starts them and runs them.
type Agent struct {
	parts    Parts
	channels map[string]channel.Channel
	cards    map[string]channel.Approvals
	commands map[string]command.Command
	ledger   *ledger
	// started holds the parts that know the owner; nil until Start has returned.
	started *startedParts
}

// place is where the owner is told: the name of the default channel, the identifier of the owner and the address of
// the owner's account in that channel.
type place struct {
	channel string
	owner   string
	address string
}

// startedParts are the parts of an agent that know the place of the owner.
type startedParts struct {
	place   place
	intake  *intake
	greeter *greeter
	turns   *turns
}

// New returns the agent of the parts. It fails with an error that names what is wrong when a part is absent, the
// default channel is not one of the channels or cannot show approvals, or two channels or two commands have one
// name.
func New(p Parts) (*Agent, error) {
	for _, part := range []struct {
		name   string
		absent bool
	}{
		{"Log", p.Log == nil}, {"Engine", p.Engine == nil}, {"Gate", p.Gate == nil}, {"Tools", p.Tools == nil},
		{"Journal", p.Journal == nil}, {"Identity", p.Identity == nil}, {"Version.Notes", p.Version.Notes == nil},
	} {
		if part.absent {
			return nil, fmt.Errorf("agent: no %s", part.name)
		}
	}
	a := &Agent{
		parts: p, channels: map[string]channel.Channel{}, cards: map[string]channel.Approvals{},
		commands: map[string]command.Command{}, ledger: &ledger{log: p.Log, journal: p.Journal, wake: make(chan struct{}, 1)},
	}
	for _, ch := range p.Channels {
		if _, ok := a.channels[ch.Name()]; ok {
			return nil, fmt.Errorf("agent: two channels named %q", ch.Name())
		}
		a.channels[ch.Name()] = ch
		if cards, ok := ch.(channel.Approvals); ok {
			a.cards[ch.Name()] = cards
		}
	}
	if _, ok := a.channels[p.DefaultChannel]; !ok {
		return nil, fmt.Errorf("agent: the default channel %q is not one of its channels", p.DefaultChannel)
	}
	if _, ok := a.cards[p.DefaultChannel]; !ok {
		return nil, fmt.Errorf("the default channel %s does not support approvals", p.DefaultChannel)
	}
	for _, c := range p.Commands {
		if _, ok := a.commands[c.Name()]; ok {
			return nil, fmt.Errorf("agent: two commands named %q", c.Name())
		}
		a.commands[c.Name()] = c
	}
	return a, nil
}

// Start finds the owner and the address of the owner's account in the default channel, gives that place to the parts,
// and reads the journal. Without an owner it fails with errNoOwner, and without an account of the owner in the
// default channel with an error that names it. A turn that was running when the core stopped stays open, and Run runs
// it again in a new engine session; a finished turn whose answer was not delivered stays open, and Run delivers it
// before it runs the next turn.
func (a *Agent) Start(ctx context.Context) error {
	user, accounts, ok, err := a.parts.Identity.Owner(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errNoOwner
	}
	i := slices.IndexFunc(accounts, func(account identity.Account) bool { return account.Channel == a.parts.DefaultChannel })
	if i < 0 {
		return fmt.Errorf("the owner has no account in the default channel %s", a.parts.DefaultChannel)
	}
	if err := a.ledger.load(ctx); err != nil {
		return err
	}
	at := place{channel: a.parts.DefaultChannel, owner: user.ID, address: accounts[i].Address}
	ap := &approvals{channels: a.cards, execute: a.parts.Gate.ExecuteApproved, place: at, ledger: a.ledger}
	a.started = &startedParts{
		place:   at,
		intake:  &intake{identity: a.parts.Identity, commands: a.commands, ledger: a.ledger},
		greeter: &greeter{version: a.parts.Version, place: at, ledger: a.ledger},
		turns: &turns{
			engine: a.parts.Engine, limits: a.parts.Limits, channels: a.channels, ledger: a.ledger, approvals: ap,
			tools: func(rec approval.Recorder, nextID func() string) tools.Provider {
				return a.parts.Tools(a.parts.Gate.ForTurn(rec, nextID))
			},
			before: map[kind]func(context.Context, *turn) error{
				kindMessage: ap.closeUnanswered, kindVersion: nothingBefore, kindApproval: ap.prepare,
			},
		},
	}
	return nil
}

// Run greets the owner on the version, then serves until ctx ends, and returns once everything it started has
// stopped. It returns the first error. Start must have returned before.
func (a *Agent) Run(ctx context.Context) error {
	if a.started == nil {
		return errNotStarted
	}
	work, stop := context.WithCancel(ctx)
	defer stop()
	parts := append(make([]func(context.Context) error, 0, 1+len(a.channels)), a.run)
	for _, ch := range a.channels {
		parts = append(parts, func(ctx context.Context) error { return a.started.intake.receive(ctx, ch) })
	}
	stopped := make(chan error, len(parts))
	for _, part := range parts {
		go func() { stopped <- part(work) }()
	}
	var first error
	for range parts {
		if err := <-stopped; err != nil && first == nil {
			first = err
			stop()
		}
	}
	return first
}

// run is the runner: it greets the owner, advances the open turns, and waits for a wake-up when it cannot advance.
// It alone tells the end of ctx from a failure: an error once ctx has ended is the core's stop.
func (a *Agent) run(ctx context.Context) error {
	err := a.started.greeter.greet(ctx)
	for err == nil {
		err = a.cycle(ctx)
	}
	if ctx.Err() != nil {
		return nil //nolint:nilerr // the one place that turns an error after the end of ctx into the core's stop (D-6).
	}
	return err
}

// cycle advances the open turns, waits for a wake-up, and reads what the journal has new; it ends with the end of
// ctx.
func (a *Agent) cycle(ctx context.Context) error {
	if err := a.started.turns.advance(ctx); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-a.ledger.wake:
	}
	return a.ledger.refresh(ctx)
}
