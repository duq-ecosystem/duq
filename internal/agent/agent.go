// Package agent is the application of the core: it moves every input into the journal, runs the turns one at a time
// in journal order, assembles the context of every model call from the journal, and delivers the answers. It reaches
// everything outside the core through ports only (A-2, A-3).
package agent

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// systemText is the system text of Duq with the place of the silence marker.
//
//go:embed system.md
var systemText string

// system returns the system text of Duq, given to the model in every call.
func system() string {
	return fmt.Sprintf(systemText, silence)
}

// compaction is the instruction that has the model summarise the conversation before it.
//
//go:embed compaction.md
var compaction string

// versionNote is the text of the input of a version: the version twice, then the notes of the versions it tells
// about.
//
//go:embed version.md
var versionNote string

// stranger is the reply to a message of anybody but the owner.
const stranger = "This is a private assistant. It does not talk to strangers."

// errNoOwner stops the start of a core whose database has no owner.
var errNoOwner = errors.New("no owner is paired; run the install command on the server")

// noAccountText is the error of a start whose owner has no account in the default channel, with the channel's name.
const noAccountText = "the owner has no account in the default channel %s"

// noApprovalsText is the error of a start whose default channel does not implement channel.Approvals.
const noApprovalsText = "the default channel %s does not support approvals"

// Limits bound the context of a model call and what the discovery of tools tells the model.
type Limits struct {
	// Tokens is the size of the context at which it is compacted.
	Tokens int64
	// KeepTurns is the number of latest turns a compaction leaves word for word.
	KeepTurns int
	// ToolsSearch is the most tools one tool_search returns.
	ToolsSearch int
	// ToolsListing is the most bytes of the servers' tools listed in the description of tool_search.
	ToolsListing int
}

// Agent is Duq.
type Agent struct {
	log      *slog.Logger
	engine   engine.Engine
	gate     *approval.Gate
	journal  journal.Journal
	identity identity.Identity
	limits   Limits
	version  Version
	channels map[string]channel.Channel
	// defaultChannel is the name of the channel the owner is greeted in.
	defaultChannel string
	engines        Engines
	connectors     Connectors
	// commands are the commands of the core by name.
	commands map[string]command.Command
	// owner is the identifier of the owner, and address the address of the owner's account in the default channel;
	// Start finds them.
	owner   string
	address string
	// greeting tells the runner, once, to greet the owner on the version: Start signals it.
	greeting chan struct{}
	// wake tells the runner that the journal has new inputs. It holds at most one signal: the runner reads everything
	// new on each.
	wake chan struct{}
	// state is owned by the runner.
	state state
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
	Log      *slog.Logger
	Engine   engine.Engine
	Gate     *approval.Gate
	Journal  journal.Journal
	Identity identity.Identity
	Limits   Limits
	Version  Version
	// DefaultChannel is the name of the channel of Channels the owner is greeted in.
	DefaultChannel string
	// Engines are the engines the agent switches among.
	Engines Engines
	// Connectors answers the commands of the connectors.
	Connectors Connectors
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
		{"Log", p.Log == nil}, {"Engine", p.Engine == nil}, {"Gate", p.Gate == nil}, {"Journal", p.Journal == nil},
		{"Identity", p.Identity == nil},
	} {
		if part.absent {
			return nil, fmt.Errorf("agent: no %s", part.name)
		}
	}
	byName := map[string]channel.Channel{}
	for _, ch := range p.Channels {
		byName[ch.Name()] = ch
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
	return &Agent{
		log: p.Log, engine: p.Engine, gate: p.Gate, journal: p.Journal, identity: p.Identity, limits: p.Limits,
		version: p.Version, channels: byName, defaultChannel: p.DefaultChannel, engines: p.Engines,
		connectors: p.Connectors, commands: commands, greeting: make(chan struct{}, 1), wake: make(chan struct{}, 1),
	}, nil
}

// Run serves until ctx ends and returns once everything it started has stopped. It returns the first error. Start
// must have returned before.
func (a *Agent) Run(ctx context.Context) error {
	work, stop := context.WithCancel(ctx)
	defer stop()
	parts := append(make([]func(context.Context) error, 0, 1+len(a.channels)), a.run)
	for _, ch := range a.channels {
		parts = append(parts, func(ctx context.Context) error { return a.receive(ctx, ch) })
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
	if _, err := a.approvalsFor(a.defaultChannel); err != nil {
		return err
	}
	user, accounts, ok, err := a.identity.Owner(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errNoOwner
	}
	a.owner = user.ID
	if err := a.refresh(ctx); err != nil {
		return err
	}
	if slices.ContainsFunc(a.state.open, func(t *turn) bool { return t.started && !t.finished }) {
		a.state.session = ""
	}
	i := slices.IndexFunc(accounts, func(account identity.Account) bool { return account.Channel == a.defaultChannel })
	if i < 0 {
		return fmt.Errorf(noAccountText, a.defaultChannel)
	}
	a.address = accounts[i].Address
	a.greeting <- struct{}{}
	return nil
}

// greet appends to the journal the input of the owner of the version, addressed to the owner's account in the default
// channel, whose text gives the model the notes of every version after the last one greeted. The journal keeps one
// input of an origin, so the owner is greeted once on a version.
func (a *Agent) greet(ctx context.Context) error {
	notes, err := a.version.Notes(a.state.lastVersion)
	if err != nil {
		return err
	}
	var told strings.Builder
	for i, n := range notes {
		if i > 0 {
			told.WriteString("\n")
		}
		fmt.Fprintf(&told, "Version %s:\n%s\n", n.Version, n.Text)
	}
	text := fmt.Sprintf(versionNote, a.version.Name, a.version.Name, told.String())
	return a.put(ctx, versionOrigin+a.version.Name, inputData{
		Kind:    kindVersion,
		Channel: a.defaultChannel,
		Address: a.address,
		User:    a.owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: text}}},
	})
}

// receive hands every message of the channel to accept.
func (a *Agent) receive(ctx context.Context, ch channel.Channel) error {
	return ch.Receive(ctx, func(ctx context.Context, m channel.Inbound) error { return a.accept(ctx, ch, m) })
}

// accept resolves the sender of the message of the channel. A message of the owner is appended to the journal with the owner
// as its user and the name of its command, but the engine command and the connectors' commands, which the core answers
// itself; anybody else is sent
// the stranger's reply, and nothing of the message is kept. A press on a choice is answered by choose. A reply that
// cannot be sent is an error, so that the message is not confirmed.
func (a *Agent) accept(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	user, known, err := a.identity.Resolve(ctx, ch.Name(), m.Sender)
	if err != nil {
		return err
	}
	if m.Approval != nil {
		if !known || !user.Owner {
			return nil
		}
		return a.put(ctx, ch.Name()+":"+m.ID, inputData{
			Kind:       kindApproval,
			Channel:    a.defaultChannel,
			Address:    a.address,
			User:       user.ID,
			ApprovalID: m.Approval.ID,
			Approved:   m.Approval.Approved,
		})
	}
	if m.Choice != nil {
		return a.choose(ctx, ch, m, known && user.Owner)
	}
	if !known || !user.Owner {
		if err := ch.Send(ctx, m.Address, stranger); err != nil {
			return fmt.Errorf("message %s:%s: send the stranger's reply: %w", ch.Name(), m.ID, err)
		}
		return nil
	}
	if c, ok := a.commands[m.Command]; ok {
		return a.runCommand(ctx, ch, m, c, strings.Fields(m.Text)[1:])
	}
	if m.Command == engineCommand {
		return a.answerEngine(ctx, ch, m)
	}
	if isConnectorCommand(m.Command) {
		return a.answerConnectors(ctx, ch, m)
	}
	return a.put(ctx, ch.Name()+":"+m.ID, inputData{
		Kind:    kindMessage,
		Channel: ch.Name(),
		Address: m.Address,
		User:    user.ID,
		Command: m.Command,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: m.Text}}},
	})
}

// put appends the input.received of the origin with the data to the journal and wakes the runner. An origin the
// journal holds is a repeat: it changes nothing and wakes nobody.
func (a *Agent) put(ctx context.Context, origin string, data inputData) error {
	e, err := event(0, inputReceived, data)
	if err != nil {
		return err
	}
	e.Origin = origin
	err = a.journal.Append(ctx, e)
	if errors.Is(err, journal.ErrDuplicate) {
		return nil
	}
	if err != nil {
		return err
	}
	a.log.Info("input received", "request_id", origin)
	select {
	case a.wake <- struct{}{}:
	default:
	}
	return nil
}

// run is the runner: it advances the open turns, and waits for a wake-up when it cannot advance.
func (a *Agent) run(ctx context.Context) error {
	for {
		if err := a.advance(ctx); err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // the context ended: the core is stopping.
			}
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-a.wake:
		case <-a.greeting:
			if err := a.greet(ctx); err != nil {
				return err
			}
		}
		if err := a.refresh(ctx); err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // the context ended: the core is stopping.
			}
			return err
		}
	}
}

// advance runs and delivers the open turns in order. It stops when none is left or when ctx ends; an answer that could
// not be sent is an error.
func (a *Agent) advance(ctx context.Context) error {
	for len(a.state.open) > 0 && ctx.Err() == nil {
		t := a.state.open[0]
		if t.finished {
			if err := a.deliver(ctx, t); err != nil {
				return err
			}
			continue
		}
		if err := a.step(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// step starts the turn, compacts the context when it has reached the limit, and gives the model the context. While it
// runs, a channel with drafts shows the turn's draft, whose id is the turn's seq; a draft that fails fails the turn. A
// call cut short by the end of ctx leaves nothing in the journal: the next start of the core runs the turn again.
func (a *Agent) step(ctx context.Context, t *turn) error {
	if t.input.Kind == kindApproval {
		proceed, err := a.prepareApprovalTurn(ctx, t)
		if err != nil || !proceed || ctx.Err() != nil {
			return err
		}
	}
	if t.input.Kind == kindMessage {
		if err := a.closeUnanswered(ctx, t); err != nil || ctx.Err() != nil {
			return err
		}
	}
	if !t.started {
		if err := a.append(ctx, t.seq, turnStarted, struct{}{}); err != nil {
			return err
		}
	}
	return a.runEngineStep(ctx, t)
}

func (a *Agent) runEngineStep(ctx context.Context, t *turn) error {
	call, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var live *drafter
	if drafts, ok := a.channels[t.input.Channel].(channel.Drafts); ok {
		live = startDrafter(call, cancel, drafts, t.input.Address, t.seq)
	}
	defer live.close()
	if a.state.size >= a.limits.Tokens {
		compacted, err := a.compact(ctx, call, t)
		if err != nil || !compacted {
			return err
		}
	}
	var rec turnRecorder
	var count int
	nextID := func() string {
		count++
		return fmt.Sprintf("%d-%d", t.seq, count)
	}
	reply, err := a.engine.Step(call, engine.Request{
		System:   system(),
		Summary:  a.state.summary,
		Messages: a.state.messages(t.seq),
		Session:  a.state.session,
		Watch:    live.watcher(),
		Tools:    discovery.New(a.gate.ForTurn(&rec, nextID), discovery.Limits{Search: a.limits.ToolsSearch, Listing: a.limits.ToolsListing}),
	})
	live.close()
	err = failure(call, err)
	switch {
	case ctx.Err() != nil:
		return nil
	case err != nil:
		return a.append(ctx, t.seq, turnFinished, finishedData{Error: err.Error()})
	}
	replied, err := event(t.seq, modelReplied, repliedData{Message: reply.Message, Usage: reply.Usage, Session: reply.Session})
	if err != nil {
		return err
	}
	reqs, err := a.approvalRequestEvents(t.seq, rec.pending)
	if err != nil {
		return err
	}
	finished, err := event(t.seq, turnFinished, finishedData{})
	if err != nil {
		return err
	}
	batch := make([]journal.Event, 0, len(reqs)+2)
	batch = append(batch, replied)
	batch = append(batch, reqs...)
	batch = append(batch, finished)
	if err := a.journal.Append(ctx, batch...); err != nil {
		return err
	}
	return a.refresh(ctx)
}

// compact has the model summarise the turns of the context that started before the turn t but the latest
// Limits.KeepTurns of them, or all of them when that leaves none, in the turn's call, and appends the summary. It
// reports whether the turn goes on: a compaction that fails, or whose turn's draft failed, finishes the turn, and one
// cut short by the end of ctx leaves nothing.
func (a *Agent) compact(ctx, call context.Context, t *turn) (bool, error) {
	through, err := a.state.cut(t.seq, a.limits.KeepTurns)
	if err != nil {
		return false, err
	}
	instruction := dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: compaction}}}
	reply, err := a.engine.Step(call, engine.Request{
		System:   system(),
		Summary:  a.state.summary,
		Messages: append(a.state.messages(through), instruction),
	})
	if ctx.Err() != nil {
		return false, nil //nolint:nilerr // the context ended: the core is stopping.
	}
	var draftErr draftError
	if failed := failure(call, err); errors.As(failed, &draftErr) {
		return false, a.append(ctx, t.seq, turnFinished, finishedData{Error: failed.Error()})
	}
	if err != nil {
		return false, a.append(ctx, t.seq, turnFinished, finishedData{Error: "context compaction failed: " + err.Error()})
	}
	if err := a.append(ctx, t.seq, contextCompacted, compactedData{Summary: reply.Message.Text(), Through: through, Usage: reply.Usage}); err != nil {
		return false, err
	}
	a.log.Info("context compacted", "request_id", t.origin)
	return true, nil
}

// deliver sends the outcome of the finished turn through the channel of its input and appends its answer.delivered;
// an answer that is the silence marker is not sent, and the turn gets answer.withheld instead. An outcome that could
// not be sent is an error and leaves the turn without answer.delivered, so that the next start of the core sends it
// again from the journal; a send cut short by the end of ctx leaves the turn the same way.
func (a *Agent) deliver(ctx context.Context, t *turn) error {
	if !t.answered {
		if err := a.deliverAnswer(ctx, t); err != nil || ctx.Err() != nil {
			return err
		}
	}
	return a.showApprovals(ctx, t)
}

func (a *Agent) deliverAnswer(ctx context.Context, t *turn) error {
	ch, ok := a.channels[t.input.Channel]
	if !ok {
		return fmt.Errorf("turn %s names the channel %q, which the core does not run", t.origin, t.input.Channel)
	}
	text, sent := t.text()
	if !sent {
		if err := a.append(ctx, t.seq, answerWithheld, struct{}{}); err != nil {
			return err
		}
		a.log.Info("answer withheld", "request_id", t.origin)
		return nil
	}
	if err := ch.Send(ctx, t.input.Address, text); err != nil {
		if ctx.Err() != nil {
			return nil //nolint:nilerr // the context ended: the core is stopping.
		}
		return fmt.Errorf("deliver the answer of %s: %w", t.origin, err)
	}
	if err := a.append(ctx, t.seq, answerDelivered, struct{}{}); err != nil {
		return err
	}
	a.log.Info("answer delivered", "request_id", t.origin)
	return nil
}

// append appends one event of the turn and reads the journal.
func (a *Agent) append(ctx context.Context, seq int64, eventType string, data any) error {
	e, err := event(seq, eventType, data)
	if err != nil {
		return err
	}
	if err := a.journal.Append(ctx, e); err != nil {
		return err
	}
	return a.refresh(ctx)
}

// refresh folds the events appended since the last read into the state.
func (a *Agent) refresh(ctx context.Context) error {
	events, err := a.journal.Read(ctx, a.state.last)
	if err != nil {
		return err
	}
	return a.state.fold(events)
}
