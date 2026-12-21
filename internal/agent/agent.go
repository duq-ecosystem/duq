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

// noAccountText is the error of a start whose owner has no account in the default channel, with the channel's name.
const noAccountText = "the owner has no account in the default channel %s"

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

// Agent is Duq: it builds its parts, starts them and runs them.
type Agent struct {
	identity identity.Identity
	channels map[string]channel.Channel
	place    *place
	// greeting tells the runner, once, to greet the owner on the version: Start signals it.
	greeting  chan struct{}
	ledger    *ledger
	intake    *intake
	greeter   *greeter
	approvals *approvals
	turns     *turns
}

// place is where the owner is told: the name of the default channel, the channel the owner is greeted in, the
// identifier of the owner and the address of the owner's account in that channel. Start finds the owner and the
// address.
type place struct {
	channel string
	owner   string
	address string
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
	// DefaultChannel is the name of the channel of Channels the owner is greeted in.
	DefaultChannel string
	// Commands are the commands of the core the agent runs; no two have one name.
	Commands []command.Command
	Channels []channel.Channel
}

// New returns the agent of the parts. It fails with an error that names what is wrong when a part is absent, the
// default channel is not one of the channels, or two commands have one name.
func New(p Parts) (*Agent, error) {
	for _, part := range []struct {
		name   string
		absent bool
	}{
		{"Log", p.Log == nil}, {"Engine", p.Engine == nil}, {"Gate", p.Gate == nil}, {"Tools", p.Tools == nil},
		{"Journal", p.Journal == nil}, {"Identity", p.Identity == nil},
	} {
		if part.absent {
			return nil, fmt.Errorf("agent: no %s", part.name)
		}
	}
	byName := map[string]channel.Channel{}
	cards := map[string]channel.Approvals{}
	for _, ch := range p.Channels {
		byName[ch.Name()] = ch
		if ap, ok := ch.(channel.Approvals); ok {
			cards[ch.Name()] = ap
		}
	}
	if _, ok := byName[p.DefaultChannel]; !ok {
		return nil, fmt.Errorf("agent: the default channel %q is not one of its channels", p.DefaultChannel)
	}
	commands := map[string]command.Command{}
	for _, c := range p.Commands {
		if _, ok := commands[c.Name()]; ok {
			return nil, fmt.Errorf("agent: two commands named %q", c.Name())
		}
		commands[c.Name()] = c
	}
	owner := &place{channel: p.DefaultChannel}
	l := &ledger{log: p.Log, journal: p.Journal, wake: make(chan struct{}, 1)}
	ap := &approvals{channels: cards, execute: p.Gate.ExecuteApproved, place: owner, ledger: l}
	l.state.kinds = map[kind]inputKind{
		kindMessage: {before: ap.closeUnanswered},
		kindVersion: {received: (*state).greeted},
		kindApproval: {
			text: (*turn).approvalAnswer, start: (*state).addApprovalContext, seen: (*turn).approvalNotice, before: ap.prepare,
		},
	}
	turnTools := func(rec approval.Recorder, nextID func() string) tools.Provider {
		return p.Tools(p.Gate.ForTurn(rec, nextID))
	}
	return &Agent{
		identity: p.Identity, channels: byName, place: owner, greeting: make(chan struct{}, 1), ledger: l,
		intake:    &intake{identity: p.Identity, commands: commands, place: owner, ledger: l},
		greeter:   &greeter{version: p.Version, place: owner, ledger: l},
		approvals: ap,
		turns: &turns{
			engine: p.Engine, tools: turnTools, limits: p.Limits, channels: byName, ledger: l, approvals: ap,
		},
	}, nil
}

// Run serves until ctx ends and returns once everything it started has stopped. It returns the first error. Start
// must have returned before.
func (a *Agent) Run(ctx context.Context) error {
	work, stop := context.WithCancel(ctx)
	defer stop()
	parts := append(make([]func(context.Context) error, 0, 1+len(a.channels)), a.run)
	for _, ch := range a.channels {
		parts = append(parts, func(ctx context.Context) error { return a.intake.receive(ctx, ch) })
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

// Start finds the owner, reads the journal, and has the runner greet the owner on the version once Run runs. A turn
// that was running when the core stopped stays open, and Run runs it again in a new engine session: the runtime's
// session may hold its message unanswered. Without an owner it fails with errNoOwner, and without an account of the
// owner in the default channel with an error that names it. A finished turn whose answer was not delivered stays
// open: Run delivers it before it runs the next turn.
func (a *Agent) Start(ctx context.Context) error {
	if _, err := a.approvals.approvalsFor(a.place.channel); err != nil {
		return err
	}
	user, accounts, ok, err := a.identity.Owner(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errNoOwner
	}
	a.place.owner = user.ID
	if err := a.ledger.refresh(ctx); err != nil {
		return err
	}
	if slices.ContainsFunc(a.ledger.state.open, func(t *turn) bool { return t.started && !t.finished }) {
		a.ledger.state.session = ""
	}
	i := slices.IndexFunc(accounts, func(account identity.Account) bool { return account.Channel == a.place.channel })
	if i < 0 {
		return fmt.Errorf(noAccountText, a.place.channel)
	}
	a.place.address = accounts[i].Address
	a.greeting <- struct{}{}
	return nil
}

// run is the runner: it advances the open turns, and waits for a wake-up when it cannot advance.
func (a *Agent) run(ctx context.Context) error {
	for {
		if err := a.turns.advance(ctx); err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // the context ended: the core is stopping.
			}
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-a.ledger.wake:
		case <-a.greeting:
			if err := a.greeter.greet(ctx); err != nil {
				return err
			}
		}
		if err := a.ledger.refresh(ctx); err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // the context ended: the core is stopping.
			}
			return err
		}
	}
}
