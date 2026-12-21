package agent

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// discard is the log of the agents of these tests.
var discard = slog.New(slog.DiscardHandler)

// owner is the identifier and chat of the owner in these tests.
const owner = "4242"

// errUnreachable is the failure of every call of a refusingChannel.
var errUnreachable = errors.New("no route to the platform")

// refusingChannel is a channel with approval cards whose every call to the platform fails.
type refusingChannel struct{ plainChannel }

func newRefusingChannel() *refusingChannel {
	return &refusingChannel{plainChannel{name: "example"}}
}

func (*refusingChannel) Send(context.Context, string, string) error { return errUnreachable }

func (*refusingChannel) Check(context.Context) error { return errUnreachable }

func (*refusingChannel) SendApproval(context.Context, string, channel.ApprovalCard) (string, error) {
	return "", errUnreachable
}

func (*refusingChannel) ResolveApproval(context.Context, string, string, channel.ApprovalStatus) error {
	return errUnreachable
}

// paired returns an identity in memory with the owner paired in the channel example.
func paired(t *testing.T) *identitytest.Identity {
	t.Helper()
	ids := identitytest.New()
	if _, err := ids.PairOwner(t.Context(), identity.Account{Channel: "example", ExternalID: owner, Address: owner}); err != nil {
		t.Fatal(err)
	}
	return ids
}

// newAgent returns the agent of the parts; a test that does not look at the log, the engine, the gate or the wrapping
// of a turn's tools leaves them out.
func newAgent(t *testing.T, p Parts) *Agent {
	t.Helper()
	if p.Log == nil {
		p.Log = discard
	}
	if p.Engine == nil {
		p.Engine = &stepEngine{}
	}
	if p.Gate == nil {
		p.Gate = approval.NewGate(toolstest.New())
	}
	if p.Tools == nil {
		p.Tools = unwrapped
	}
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// unwrapped gives a turn the tools of the gate as they are.
func unwrapped(p tools.Provider) tools.Provider { return p }

// allParts returns the parts of an agent of the owner of paired whose one channel is ch.
func allParts(t *testing.T, ch channel.Channel) Parts {
	t.Helper()
	return Parts{
		Log: discard, Engine: &stepEngine{}, Gate: approval.NewGate(toolstest.New()), Tools: unwrapped,
		Journal:  journaltest.New(),
		Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(),
		Channels: []channel.Channel{ch},
	}
}

func TestPipelineTheAgentIsNotBuiltWithoutItsGate(t *testing.T) {
	t.Parallel()
	p := allParts(t, &plainChannel{name: "example"})
	p.Gate = nil

	a, err := New(p)

	if a != nil || err == nil || !strings.Contains(err.Error(), "Gate") {
		t.Fatalf("New returned %v, %v; want no agent and an error that names the Gate", a, err)
	}
}

func TestPipelineTheApplicationIsNotBuiltWithoutTheWrappingOfATurnsTools(t *testing.T) {
	t.Parallel()
	p := allParts(t, &plainChannel{name: "example"})
	p.Tools = nil

	a, err := New(p)

	if a != nil || err == nil || err.Error() != "agent: no Tools" {
		t.Fatalf("New returned %v, %v; want no agent and the error agent: no Tools", a, err)
	}
}

func TestTheAgentIsNotBuiltWithoutItsDefaultChannel(t *testing.T) {
	t.Parallel()
	p := allParts(t, &plainChannel{name: "example"})
	p.DefaultChannel = "signal"

	a, err := New(p)

	if a != nil || err == nil || !strings.Contains(err.Error(), `"signal"`) {
		t.Fatalf("New returned %v, %v; want no agent and an error that names the channel signal", a, err)
	}
}

// current is the version of the agents of these tests that do not look at the greeting of a version.
var current = Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) {
	return []Note{{Version: "1.2.3.4", Text: "Reads voice messages."}}, nil
}}

// appendEvent appends one event and returns its seq.
func appendEvent(t *testing.T, j journal.Journal, e journal.Event) int64 {
	t.Helper()
	ctx := context.Background()
	if err := j.Append(ctx, e); err != nil {
		t.Fatal(err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	return events[len(events)-1].Seq
}

// mustEvent returns the event of the turn with the data.
func mustEvent(t *testing.T, turn int64, eventType string, data any) journal.Event {
	t.Helper()
	e, err := event(turn, eventType, data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// types returns the types of the events of the journal, in order.
func types(t *testing.T, j journal.Journal) []string {
	t.Helper()
	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func TestCoreWithoutAnOwnerDoesNotStart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: identitytest.New(), Limits: Limits{Tokens: 1}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := a.Start(context.Background())
	if err == nil || err.Error() != "no owner is paired; run the install command on the server" {
		t.Fatalf("Start returned %v, want the error that no owner is paired", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestUndeliveredAnswerStopsTheCore(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	input := mustEvent(t, 0, inputReceived, inputData{
		Kind:    kindMessage,
		Channel: ch.Name(),
		Address: owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "one"}}},
	})
	input.Origin = "example:1"
	seq := appendEvent(t, j, input)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "answer"}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	if err := a.turns.advance(ctx); err == nil {
		t.Fatal("advance returned nil although the answer could not be sent")
	}
	if got := types(t, j); got[len(got)-1] != turnFinished {
		t.Fatalf("the journal holds %v, want it to end with %s", got, turnFinished)
	}
}

func TestASilentAnswerNeedsNoChannel(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	input := mustEvent(t, 0, inputReceived, inputData{
		Kind:    kindMessage,
		Channel: ch.Name(),
		Address: owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "one"}}},
	})
	input.Origin = "example:1"
	seq := appendEvent(t, j, input)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: silence}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	if err := a.turns.advance(ctx); err != nil {
		t.Fatalf("advance returned %v, want nothing sent and no error", err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Type != answerWithheld || last.Turn != seq || string(last.Data) != "{}" {
		t.Fatalf("the journal ends with %s of turn %d holding %s, want %s of turn %d holding {}", last.Type, last.Turn, last.Data, answerWithheld, seq)
	}
}

func TestMessageOfAStrangerIsNotKept(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"})

	if err == nil || !strings.Contains(err.Error(), "send the stranger's reply") || !errors.Is(err, errUnreachable) {
		t.Fatalf("accept returned %v, want the error of sending the stranger's reply", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestAStrangersTextlessMessageGetsTheStrangersReply(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := &plainChannel{name: "example"}
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41"}); err != nil {
		t.Fatal(err)
	}

	if got, want := ch.Sent(), []sentText{{address: "41", text: stranger}}; !slices.Equal(got, want) {
		t.Errorf("the stranger is sent %q, want the stranger's reply", sentTexts(got))
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
}

func TestTheOwnersTextlessMessageGetsTheFixedReply(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := &plainChannel{name: "example"}
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner}); err != nil {
		t.Fatal(err)
	}

	if got, want := ch.Sent(), []sentText{{address: owner, text: onlyText}}; !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want the fixed reply", sentTexts(got))
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
}

func TestUnsentFixedReplyLeavesTheUpdateUnconfirmed(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner})

	if err == nil || !strings.Contains(err.Error(), "send the fixed reply") || !errors.Is(err, errUnreachable) {
		t.Fatalf("accept returned %v, want the error of sending the fixed reply", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestABareStartOfTheOwnerEntersTheJournalWithItsCommand(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/start", Command: "start"}); err != nil {
		t.Fatal(err)
	}

	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != inputReceived {
		t.Fatalf("the journal holds %+v, want the input.received of the start", events)
	}
	var data inputData
	if err := json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.Command != "start" || data.Message.Text() != "/start" {
		t.Fatalf("the input.received holds the command %q and the text %q, want %q and %q", data.Command, data.Message.Text(), "start", "/start")
	}
}

func TestAStartOfAStrangerGetsTheStrangersReply(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/start", Command: "start"})

	if err == nil || !strings.Contains(err.Error(), "send the stranger's reply") {
		t.Fatalf("accept returned %v, want the error of sending the stranger's reply", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestACommandOfTheOwnerEntersTheJournal(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/help", Command: "help"}); err != nil {
		t.Fatal(err)
	}
	if got := types(t, j); len(got) != 1 || got[0] != inputReceived {
		t.Fatalf("the journal holds %v, want the input.received of the command", got)
	}
}

func TestTheInputOfTheOwnerNamesTheOwner(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	ids := paired(t)
	user, _, _, err := ids.Owner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a := newAgent(t, Parts{Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.ledger.wake:
	default:
		t.Fatal("accept did not wake the runner")
	}

	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != inputReceived || events[0].Origin != "example:7" {
		t.Fatalf("the journal holds %+v, want one input.received of example:7", events)
	}
	var data struct {
		User string `json:"user"`
	}
	if err := json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.User != user.ID {
		t.Fatalf("the input.received names the user %q, want the owner %q", data.User, user.ID)
	}
}

func TestTheSameMessageHandedTwiceIsRecordedOnce(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	m := channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"}

	if err := a.intake.accept(context.Background(), ch, m); err != nil {
		t.Fatal(err)
	}
	<-a.ledger.wake
	if err := a.intake.accept(context.Background(), ch, m); err != nil {
		t.Fatalf("accept of the message again returned %v, want it confirmed", err)
	}

	if got := types(t, j); len(got) != 1 {
		t.Fatalf("the journal holds %v, want one input.received", got)
	}
	select {
	case <-a.ledger.wake:
		t.Fatal("the repeat woke the runner")
	default:
	}
}

// failingJournal is a journal in memory whose every append fails.
type failingJournal struct{ *journaltest.Journal }

// errJournal is the error of every append of a failingJournal.
var errJournal = errors.New("the journal is unreachable")

func (failingJournal) Append(context.Context, ...journal.Event) error { return errJournal }

// appendsJournal is a journal in memory that records the types of the events of each append.
type appendsJournal struct {
	*journaltest.Journal
	mu      sync.Mutex
	appends [][]string
}

func (j *appendsJournal) Append(ctx context.Context, events ...journal.Event) error {
	appended := make([]string, 0, len(events))
	for _, e := range events {
		appended = append(appended, e.Type)
	}
	j.mu.Lock()
	j.appends = append(j.appends, appended)
	j.mu.Unlock()
	return j.Journal.Append(ctx, events...)
}

// Appends returns the types of the events of each append, in order.
func (j *appendsJournal) Appends() [][]string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.appends)
}

func TestAJournalThatFailsDoesNotConfirmTheMessage(t *testing.T) {
	t.Parallel()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: failingJournal{journaltest.New()}, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"})

	if !errors.Is(err, errJournal) {
		t.Fatalf("accept returned %v, want the journal's error", err)
	}
}

func TestAnInputAppendedBeforeAStopIsTheNextTurnAfterTheStart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	input := mustEvent(t, 0, inputReceived, inputData{
		Kind:    kindMessage,
		Channel: ch.Name(),
		Address: owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
	})
	input.Origin = "example:1"
	seq := appendEvent(t, j, input)
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(a.ledger.state.open) != 1 || a.ledger.state.open[0].seq != seq || a.ledger.state.open[0].started {
		t.Fatalf("the open turns are %+v, want the turn of the input %d, not started, alone", a.ledger.state.open, seq)
	}
}

// interrupted appends to the journal an answered turn whose model.replied carries the session "kept", then the
// input.received and the turn.started of a turn the core stopped in, and returns the seq of that turn.
func interrupted(t *testing.T, j journal.Journal, channelName string) int64 {
	t.Helper()
	input := func(origin, text string) int64 {
		e := mustEvent(t, 0, inputReceived, inputData{
			Kind: kindMessage, Channel: channelName, Address: owner, Message: textOf(dialog.User, text),
		})
		e.Origin = origin
		return appendEvent(t, j, e)
	}
	answered := input("example:1", "first")
	appendEvent(t, j, mustEvent(t, answered, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, answered, modelReplied, repliedData{Message: textOf(dialog.Assistant, "one"), Session: "kept"}))
	appendEvent(t, j, mustEvent(t, answered, turnFinished, finishedData{}))
	appendEvent(t, j, mustEvent(t, answered, answerDelivered, struct{}{}))
	running := input("example:2", "second")
	appendEvent(t, j, mustEvent(t, running, turnStarted, struct{}{}))
	return running
}

func TestATurnTheCoreStoppedInStaysOpenAfterTheStart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	seq := interrupted(t, j, ch.Name())
	before := types(t, j)
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	if after := types(t, j); !slices.Equal(after, before) {
		t.Fatalf("the journal holds %v after the start, want %v: the start appends nothing for the turn", after, before)
	}
	if len(a.ledger.state.open) != 1 || a.ledger.state.open[0].seq != seq || !a.ledger.state.open[0].started || a.ledger.state.open[0].finished {
		t.Fatalf("the open turns are %+v, want the turn %d, started and not finished, alone", a.ledger.state.open, seq)
	}
}

func TestATurnTheCoreStoppedInIsRunAgainInANewEngineSession(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	interrupted(t, j, ch.Name())
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	if a.ledger.state.session != "" {
		t.Fatalf("the engine session after the start is %q, want none", a.ledger.state.session)
	}
}

func TestAMessagesInputHasTheKindMessage(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})

	if err := a.intake.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"}); err != nil {
		t.Fatal(err)
	}

	events, err := j.Read(context.Background(), 0)
	if err != nil || len(events) != 1 {
		t.Fatalf("the journal holds %+v (%v), want one input.received", events, err)
	}
	var data struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.Kind != "message" {
		t.Fatalf("the input.received of example:7 has the kind %q, want message", data.Kind)
	}
}

// answers returns an engine that answers every step with text.
func answers(text string) *stepEngine {
	return &stepEngine{run: func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{Message: textOf(dialog.Assistant, text), Usage: dialog.Usage{InputTokens: 1, OutputTokens: 1}}, nil
	}}
}

func TestPipelineAnAnswerOfWhiteSpaceFailsTheTurn(t *testing.T) {
	t.Parallel()
	ch := &approvalChannel{plainChannel: plainChannel{name: "example"}}
	a := newAgent(t, Parts{Engine: answers("\n  "), Journal: journaltest.New(), Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	take(ctx, t, a, ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"})

	if got, want := ch.Sent(), []sentText{{address: owner, text: "Turn failed: " + engine.ErrNoText.Error()}}; !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want the failure of no text", sentTexts(got))
	}
}

func TestASummaryOfWhiteSpaceFailsTheCompaction(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := &approvalChannel{plainChannel: plainChannel{name: "example"}}
	in := mustEvent(t, 0, inputReceived, inputData{Kind: kindMessage, Channel: ch.Name(), Address: owner, Message: textOf(dialog.User, "first")})
	in.Origin = "example:1"
	seq := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{Message: textOf(dialog.Assistant, "one"), Usage: dialog.Usage{InputTokens: 200, OutputTokens: 50}}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	appendEvent(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))
	a := newAgent(t, Parts{Engine: answers(" \n"), Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Channels: []channel.Channel{ch}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	take(ctx, t, a, ch, channel.Inbound{ID: "8", Sender: owner, Address: owner, Text: "second"})

	if got, want := ch.Sent(), []sentText{{address: owner, text: "Turn failed: context compaction failed: " + engine.ErrNoText.Error()}}; !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want the failure of the compaction", sentTexts(got))
	}
}
