// Package agent is the application of the core: it moves every input into the journal, runs the turns one at a time
// in journal order, assembles the context of every model call from the journal, and delivers the answers. It reaches
// everything outside the core through ports only (A-2, A-3).
package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
	"golang.org/x/sync/errgroup"
)

// errNoOwner stops the start of a core whose database has no owner.
var errNoOwner = errors.New("no owner is paired; run the install command on the server")

// errNotStarted is the error of Run and Notify called before Start has returned.
var errNotStarted = errors.New("agent: not started")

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
	// EngineName is the name of the engine Engine is: the one whose sessions the agent has it continue.
	EngineName string
	// EngineDown is the message sent to the owner when the engine's service has not answered in time.
	EngineDown string
	// Gate is the approval gate (A-12): the tools of one turn, whose calls with consequences it records as pending
	// approvals, and the run of an approved call.
	Gate *approval.Gate
	// Tools wraps the source of a turn the gate gives before the model is given its provider.
	Tools     func(tools.Source) tools.Provider
	Journal   journal.Journal
	Identity  identity.Identity
	Allowlist identity.Allowlist
	Locations identity.Locations
	Geocoder  identity.Geocoder
	// Fits reports whether the context of a request is within what one request of the engine carries: the engine's
	// own measure, which the context is compacted by.
	Fits func(engine.Request) bool
	// CompactEngine optionally runs context compaction calls (such as CheapEngine); defaults to Engine when nil.
	CompactEngine engine.Engine
	// CompactWatermark optionally reports whether the main session context remains within the background compaction
	// high-watermark; when false once the turn queue becomes idle, older turns before KeepTurns are compacted asynchronously.
	CompactWatermark func(engine.Request) bool
	// KeepTurns is the number of latest turns a compaction leaves word for word.
	KeepTurns int
	Version   Version
	// DefaultChannel is the name of the channel of Channels the owner is greeted in and shown approvals in.
	DefaultChannel string
	// ClientOrigin is the HTTPS origin of the client (Mini App), set as the chat menu button when non-empty.
	ClientOrigin string
	// Commands are the commands of the core the agent runs; no two have one name.
	Commands []command.Command
	Channels []channel.Channel
	// ChatTools are safe chat-local tools offered on non-owner turns.
	ChatTools []tools.Tool
	// Speech is the optional speech port for voice message transcription and synthesis.
	Speech speech.Speech
	// OnApprovalDone is optionally called when a kindApproval turn finishes and is delivered.
	OnApprovalDone func(ctx context.Context, tool string, approved bool, outcome string)
	// NodeLabel optionally resolves a node's technical name to a human-readable "title — description" label.
	NodeLabel func(name string) string
	// StartTurn optionally opens a trace context for a turn and returns its derived context and completion callback.
	StartTurn func(ctx context.Context, turn int64, kind, channel string) (context.Context, func(outcome string, err error))
	// TagCompaction optionally tags ctx as a compaction invocation for turn.
	TagCompaction func(ctx context.Context, turn int64) context.Context
}

// Agent is Duq: it builds its parts, starts them and runs them.
type Agent struct {
	parts    Parts
	channels map[string]channel.Channel
	// cards are the approval cards of the default channel.
	cards    channel.Approvals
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

// input returns the core's own input of the kind k with the text, addressed to the owner.
func (p place) input(k kind, text string) inputData {
	return inputData{Kind: k, Channel: p.channel, Address: p.address, User: p.owner, Message: dialog.TextMessage(dialog.User, text)}
}

// startedParts are the parts of an agent that know the place of the owner.
type startedParts struct {
	place   place
	intake  *intake
	greeter *greeter
	turns   *turns
}

// New returns the agent of the parts. It fails with an error that names what is wrong when a part is absent, the
// default channel is not one of the channels or cannot show approvals, or two channels or two commands have one name.
func New(p Parts) (*Agent, error) {
	for _, part := range []struct {
		name   string
		absent bool
	}{
		{"Log", p.Log == nil}, {"Engine", p.Engine == nil}, {"EngineName", p.EngineName == ""}, {"Gate", p.Gate == nil}, {"Tools", p.Tools == nil},
		{"Journal", p.Journal == nil}, {"Identity", p.Identity == nil}, {"Fits", p.Fits == nil}, {"Version.Notes", p.Version.Notes == nil},
	} {
		if part.absent {
			return nil, fmt.Errorf("agent: no %s", part.name)
		}
	}
	if p.Locations == nil {
		if locs, ok := p.Identity.(identity.Locations); ok {
			p.Locations = locs
		}
	}
	compiled := compilePersona(p)
	a := &Agent{
		parts: p,
		ledger: &ledger{
			log:          p.Log,
			journal:      p.Journal,
			wake:         make(chan struct{}, 1),
			talkerSystem: compiled.Talker,
			state:        state{engine: p.EngineName, system: compiled.Agent, nodeLabel: p.NodeLabel},
		},
	}
	var err error
	if a.channels, err = byName("channels", p.Channels); err != nil {
		return nil, err
	}
	defaultChannel, ok := a.channels[p.DefaultChannel]
	if !ok {
		return nil, fmt.Errorf("agent: the default channel %q is not one of its channels", p.DefaultChannel)
	}
	if a.cards, ok = defaultChannel.(channel.Approvals); !ok {
		return nil, fmt.Errorf("agent: the default channel %s does not support approvals", p.DefaultChannel)
	}
	if a.commands, err = byName("commands", p.Commands); err != nil {
		return nil, err
	}
	return a, nil
}

// byName returns the parts of one kind by their names; two of one name are an error that names it.
func byName[P interface{ Name() string }](kind string, parts []P) (map[string]P, error) {
	named := make(map[string]P, len(parts))
	for _, part := range parts {
		if _, ok := named[part.Name()]; ok {
			return nil, fmt.Errorf("agent: two %s named %q", kind, part.Name())
		}
		named[part.Name()] = part
	}
	return named, nil
}

// Start finds the owner and the address of the owner's account in the default channel, gives that place to the parts,
// and reads the journal. Without an owner it fails with errNoOwner, and without an account of the owner in the
// default channel with an error that names it, with an open turn the core cannot run with the error of runnable, and
// with a channel whose menu does not take the commands of the agent with the error of showMenu.
// A turn that was running when the core stopped stays open, and Run runs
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
	a.ledger.setOwnerLanguage(user.Language)
	if err := a.ledger.load(ctx, a.runnable); err != nil {
		return err
	}
	if err := a.showMenu(ctx); err != nil {
		return err
	}
	if a.parts.ClientOrigin != "" {
		if clients, ok := a.channels[a.parts.DefaultChannel].(channel.Clients); ok {
			if err := clients.SetClient(ctx, accounts[i].Address, "Duq", a.parts.ClientOrigin); err != nil {
				return fmt.Errorf("the client menu of the channel %s: %w", a.parts.DefaultChannel, err)
			}
		}
	}
	a.ledger.answers.Store(true)
	at := place{channel: a.parts.DefaultChannel, owner: user.ID, address: accounts[i].Address}
	ap := &approvals{
		log: a.parts.Log, cards: a.cards, channels: a.channels, execute: a.parts.Gate.ExecuteApproved, place: at, ledger: a.ledger,
	}
	a.started = &startedParts{
		place:   at,
		intake:  &intake{log: a.parts.Log, identity: a.parts.Identity, allowlist: a.parts.Allowlist, locations: a.parts.Locations, geocoder: a.parts.Geocoder, defaultChan: a.channels[a.parts.DefaultChannel], speech: a.parts.Speech, commands: a.commands, place: at, ledger: a.ledger},
		greeter: &greeter{version: a.parts.Version, place: at, ledger: a.ledger},
		turns: &turns{
			log: a.parts.Log, engine: a.parts.Engine, compactEngine: cmp.Or(a.parts.CompactEngine, a.parts.Engine),
			engineDown: a.parts.EngineDown, fits: a.parts.Fits, compactWatermark: a.parts.CompactWatermark, keepTurns: a.parts.KeepTurns,
			channels: a.channels, commands: a.commands, ledger: a.ledger, approvals: ap, place: at, allowlist: a.parts.Allowlist,
			locations: a.parts.Locations, speech: a.parts.Speech, onApprovalDone: a.parts.OnApprovalDone, chatTools: slices.Clone(a.parts.ChatTools),
			startTurn: a.parts.StartTurn, tagCompaction: a.parts.TagCompaction,
			tools: func(record func(approval.Pending)) tools.Provider {
				return a.parts.Tools(a.parts.Gate.ForTurn(record))
			},
		},
	}
	return nil
}

// showMenu makes the commands of the agent, in their order, the commands every channel with a menu offers; a menu its
// platform does not take is an error that names the channel.
func (a *Agent) showMenu(ctx context.Context) error {
	commands := make([]channel.Command, 0, len(a.parts.Commands))
	for _, c := range a.parts.Commands {
		commands = append(commands, channel.Command{Name: c.Name(), Description: c.Description()})
	}
	for _, ch := range a.parts.Channels {
		if menu, ok := ch.(channel.Menu); ok {
			if err := menu.SetMenu(ctx, commands); err != nil {
				return fmt.Errorf("the menu of the channel %s: %w", ch.Name(), err)
			}
		}
	}
	return nil
}

// runnable is the error of an open turn of the journal this core cannot run: one of a channel it does not run, or of
// a command it does not have. It is asked once, of the turns the start finds: every later turn comes from a channel
// and a command of this core.
func (a *Agent) runnable(t *turn) error {
	if _, ok := a.channels[t.input.Channel]; !ok {
		return fmt.Errorf("turn %s names the channel %q, which the core does not run", t.origin, t.input.Channel)
	}
	if _, ok := a.commands[t.input.Command]; t.input.Kind == kindCommand && !ok {
		return fmt.Errorf("turn %s names the command %q, which the core does not have", t.origin, t.input.Command)
	}
	return nil
}

// Run greets the owner on the version, then serves until ctx ends, and returns once everything it started has
// stopped. It returns the first error of its parts. The core's stop is the end of ctx, and a part that ends by it
// ends with the error of ctx: that error, by what it is and not by when it came, is the one that is no error of Run,
// here and nowhere else. Start must have returned before.
func (a *Agent) Run(ctx context.Context) error {
	if a.started == nil {
		return errNotStarted
	}
	parts, work := errgroup.WithContext(ctx)
	part := func(serve func() error) {
		parts.Go(func() error {
			if err := serve(); !errors.Is(err, context.Canceled) {
				return err
			}
			return nil
		})
	}
	part(func() error { return a.run(work) })
	if rec, ok := a.channels[a.parts.DefaultChannel].(channel.Recovery); ok {
		part(func() error {
			for {
				select {
				case <-work.Done():
					return work.Err()
				case <-rec.Recovered():
					a.ledger.answers.Store(true)
					a.ledger.signalWake()
				}
			}
		})
	}
	for _, ch := range a.channels {
		part(func() error {
			return ch.Receive(work, func(ctx context.Context, m channel.Inbound) error { return a.started.intake.accept(ctx, ch, m) })
		})
	}
	return parts.Wait()
}

// Snapshot returns the latest lock-free conversation snapshot for the fast talker, or nil before the first fold.
func (a *Agent) Snapshot() *Snapshot {
	return a.ledger.snapshot.Load()
}

// CommitTalk appends one atomic kind="talk" turn batch to the journal without touching pending approvals.
// Empty userText, or empty playedText without toolParts, leaves zero journal events.
func (a *Agent) CommitTalk(ctx context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage, toolParts ...dialog.Part) error {
	return a.CommitTalkDuration(ctx, origin, node, userText, playedText, interrupted, 0, usage, toolParts...)
}

// CommitTalkDuration appends one atomic kind="talk" turn batch with the measured wall-clock duration.
// Empty userText, or empty playedText without toolParts, leaves zero journal events.
func (a *Agent) CommitTalkDuration(ctx context.Context, origin, node, userText, playedText string, interrupted bool, duration time.Duration, usage dialog.Usage, toolParts ...dialog.Part) error {
	if strings.TrimSpace(userText) == "" || (strings.TrimSpace(playedText) == "" && len(toolParts) == 0) {
		return nil
	}
	user := "owner"
	if a.started != nil {
		user = a.started.place.owner
	}
	var durMs int64
	if duration > 0 {
		durMs = max(duration.Milliseconds(), 1)
	}
	replyMsg := engine.Message(false, "", playedText, toolParts...)
	in := inputData{
		Kind:     kindTalk,
		Channel:  "node",
		Address:  node,
		User:     user,
		Modality: "voice",
		Node:     node,
		Message:  dialog.TextMessage(dialog.User, userText),
	}
	records := []record{
		inputReceived.of(in),
		turnStarted.of(noData{}),
		modelReplied.of(repliedData{
			Message:     replyMsg,
			Usage:       usage,
			Engine:      a.parts.EngineName,
			Level:       "cheap",
			Modality:    "voice",
			Interrupted: interrupted,
			DurationMs:  durMs,
		}),
		turnFinished.of(finishedData{}),
		answerDelivered.of(noData{}),
	}
	events := make([]journal.Event, 0, len(records))
	for i, r := range records {
		raw, err := r.data()
		if err != nil {
			return err
		}
		ev := journal.Event{Type: r.eventType, Data: raw}
		if i == 0 {
			ev.Origin = origin
		}
		events = append(events, ev)
	}
	userMsg := (&turn{input: in}).messageSeen(a.parts.NodeLabel, "")
	if err := a.parts.Journal.Append(ctx, events...); err != nil {
		if errors.Is(err, journal.ErrDuplicate) {
			return nil
		}
		return err
	}
	a.ledger.recordTalk(origin, userMsg, replyMsg, interrupted)
	a.ledger.signalWake()
	return nil
}

// run is the runner: it greets the owner, then advances the open turns, waits for a wake-up when it cannot advance,
// and reads what the journal has new, until ctx ends.
func (a *Agent) run(ctx context.Context) error {
	err := a.started.greeter.greet(ctx)
	for err == nil {
		if err = a.started.turns.advance(ctx); err == nil {
			err = a.ledger.await(ctx)
		}
	}
	return err
}
