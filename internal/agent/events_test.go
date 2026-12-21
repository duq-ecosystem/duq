package agent

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

func TestContextHoldsWhatTheOwnerWasToldAboutAFailedTurn(t *testing.T) {
	t.Parallel()
	input, err := json.Marshal(inputData{Kind: kindMessage, Channel: "example", Address: "1", Message: dialog.Message{
		Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "first"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	failed, err := json.Marshal(finishedData{Error: "the model did not answer in time."})
	if err != nil {
		t.Fatal(err)
	}
	s := &state{kinds: messageKinds, session: "kept"}
	if err := s.fold([]journal.Event{
		{Seq: 1, Type: inputReceived, Origin: "a", Data: input},
		{Seq: 2, Turn: 1, Type: turnStarted, Data: json.RawMessage(`{}`)},
		{Seq: 3, Turn: 1, Type: turnFinished, Data: failed},
	}); err != nil {
		t.Fatal(err)
	}
	if s.session != "" {
		t.Fatalf("the session %q is kept after a failed turn", s.session)
	}
	messages := s.messages(1)
	if len(messages) != 2 {
		t.Fatalf("context holds %d messages, want the input and what the owner was told", len(messages))
	}
	if got := messages[1]; got.Role != dialog.Assistant || got.Text() != "Turn failed: the model did not answer in time." {
		t.Fatalf("the context ends with %q of the role %q", got.Text(), got.Role)
	}
}

func TestTheNextTurnSeesTheSilentTurn(t *testing.T) {
	t.Parallel()
	input, err := json.Marshal(inputData{Kind: kindMessage, Channel: "example", Address: "1", Message: dialog.Message{
		Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "ok"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	replied, err := json.Marshal(repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: silence}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		Session: "kept",
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &state{kinds: messageKinds}
	if err := s.fold([]journal.Event{
		{Seq: 1, Type: inputReceived, Origin: "a", Data: input},
		{Seq: 2, Turn: 1, Type: turnStarted, Data: json.RawMessage(`{}`)},
		{Seq: 3, Turn: 1, Type: modelReplied, Data: replied},
		{Seq: 4, Turn: 1, Type: turnFinished, Data: json.RawMessage(`{}`)},
		{Seq: 5, Turn: 1, Type: answerWithheld, Data: json.RawMessage(`{}`)},
	}); err != nil {
		t.Fatal(err)
	}
	if len(s.open) != 0 {
		t.Fatalf("%d turns are open after answer.withheld, want none", len(s.open))
	}
	if s.session != "kept" {
		t.Fatalf("the session is %q after a silent turn, want the session of its model.replied", s.session)
	}
	messages := s.messages(1)
	if len(messages) != 2 || messages[0].Text() != "ok" || messages[1].Role != dialog.Assistant || messages[1].Text() != silence {
		t.Fatalf("the context holds %v, want the input ok and the assistant's %s", messages, silence)
	}
}

func TestTheJournalKeepsTheCacheCountOfACall(t *testing.T) {
	t.Parallel()
	input, err := json.Marshal(inputData{Kind: kindMessage, Channel: "example", Address: "1", Message: dialog.Message{
		Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hi"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	replied, err := json.Marshal(repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
		Usage:   dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000},
	})
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Usage json.RawMessage `json:"usage"`
	}
	if err := json.Unmarshal(replied, &data); err != nil {
		t.Fatal(err)
	}
	if want := `{"input_tokens":1200,"output_tokens":50,"cache_read_input_tokens":1000}`; string(data.Usage) != want {
		t.Fatalf("the usage of the model.replied is %s, want %s", data.Usage, want)
	}
	s := &state{kinds: messageKinds}
	if err := s.fold([]journal.Event{
		{Seq: 1, Type: inputReceived, Origin: "a", Data: input},
		{Seq: 2, Turn: 1, Type: turnStarted, Data: json.RawMessage(`{}`)},
		{Seq: 3, Turn: 1, Type: modelReplied, Data: replied},
	}); err != nil {
		t.Fatal(err)
	}
	if s.size != 1250 {
		t.Fatalf("the size of the context is %d, want 1250", s.size)
	}
}

// conversation folds the events of a conversation into a state one by one, numbering them as the journal does.
type conversation struct {
	t     *testing.T
	state state
	seq   int64
}

// messageKinds is the table of kinds of a state that folds the inputs of messages alone.
var messageKinds = map[kind]inputKind{kindMessage: {}}

// newConversation returns the conversation of the test without an event.
func newConversation(t *testing.T) *conversation {
	t.Helper()
	return &conversation{t: t, state: state{kinds: messageKinds}}
}

// add folds an event of the turn with the data and returns its seq.
func (c *conversation) add(turn int64, eventType string, data any) int64 {
	c.t.Helper()
	c.seq++
	e := mustEvent(c.t, turn, eventType, data)
	e.Seq, e.Origin = c.seq, strconv.FormatInt(c.seq, 10)
	if err := c.state.fold([]journal.Event{e}); err != nil {
		c.t.Fatal(err)
	}
	return c.seq
}

// start folds the input.received and turn.started of a turn whose input is the text, and returns the turn's seq.
func (c *conversation) start(text string) int64 {
	c.t.Helper()
	turn := c.add(0, inputReceived, inputData{Kind: kindMessage, Channel: "example", Address: "1", Message: textOf(dialog.User, text)})
	c.add(turn, turnStarted, struct{}{})
	return turn
}

// answer folds the model.replied with the text, the turn.finished and the answer.delivered of the turn.
func (c *conversation) answer(turn int64, text string) {
	c.t.Helper()
	c.add(turn, modelReplied, repliedData{Message: textOf(dialog.Assistant, text), Usage: dialog.Usage{InputTokens: 100, OutputTokens: 10}})
	c.add(turn, turnFinished, finishedData{})
	c.add(turn, answerDelivered, struct{}{})
}

// textOf is a message of the role with one text part.
func textOf(role dialog.Role, text string) dialog.Message {
	return dialog.Message{Role: role, Parts: []dialog.Part{{Type: dialog.Text, Content: text}}}
}

func TestTheNextTurnsContextContinuesThePreviousOne(t *testing.T) {
	t.Parallel()
	c := newConversation(t)
	c.answer(c.start("first"), "one")
	second := c.start("second")
	before := c.state.messages(second)
	c.answer(second, "two")
	third := c.start("third")
	want := append(slices.Clone(before), textOf(dialog.Assistant, "two"), textOf(dialog.User, "third"))
	if got := c.state.messages(third); !reflect.DeepEqual(got, want) {
		t.Fatalf("the context of the third turn is %v, want %v", got, want)
	}
}

func TestAFailedTurnKeepsTheBeginningOfTheContext(t *testing.T) {
	t.Parallel()
	c := newConversation(t)
	c.answer(c.start("first"), "one")
	second := c.start("second")
	before := c.state.messages(second)
	c.add(second, turnFinished, finishedData{Error: "the model did not answer in time."})
	c.add(second, answerDelivered, struct{}{})
	third := c.start("third")
	want := append(slices.Clone(before),
		textOf(dialog.Assistant, "Turn failed: the model did not answer in time."), textOf(dialog.User, "third"))
	if got := c.state.messages(third); !reflect.DeepEqual(got, want) {
		t.Fatalf("the context of the third turn is %v, want %v", got, want)
	}
}

func TestTheSummarisingCallContinuesTheContext(t *testing.T) {
	t.Parallel()
	c := newConversation(t)
	c.answer(c.start("first"), "one")
	c.answer(c.start("second"), "two")
	third := c.start("third")
	before := c.state.messages(third)
	c.answer(third, "three")
	fourth := c.start("fourth")
	through, err := c.state.cut(fourth, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := c.state.messages(through)
	if want := before[:4]; !reflect.DeepEqual(got, want) {
		t.Fatalf("the summarising call summarises %v, want the first two turns as the third turn's call sent them, %v", got, want)
	}
}

func TestACutOfNoEarlierTurnFails(t *testing.T) {
	t.Parallel()
	c := newConversation(t)
	first := c.start("first")
	if through, err := c.state.cut(first, 1); err == nil {
		t.Fatalf("cut returned %d, nil; want an error for a context without an earlier turn", through)
	}
}

func TestTheModelSeesTheMarkOfACommand(t *testing.T) {
	t.Parallel()
	c := newConversation(t)
	help := c.add(0, inputReceived, inputData{Kind: kindMessage, Channel: "example", Address: "1", Command: "help", Message: textOf(dialog.User, "/help")})
	c.add(help, turnStarted, struct{}{})
	c.answer(help, "Ask me anything.")
	plain := c.start("/notacommand")
	want := []dialog.Message{
		textOf(dialog.User, "[command /help]\n/help"), textOf(dialog.Assistant, "Ask me anything."), textOf(dialog.User, "/notacommand"),
	}
	if got := c.state.messages(plain); !reflect.DeepEqual(got, want) {
		t.Fatalf("the context of the turn is %v, want %v", got, want)
	}
	through, err := c.state.cut(plain, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.state.messages(through); !reflect.DeepEqual(got, want[:2]) {
		t.Fatalf("the summarising call summarises %v, want the turn of the command as its call sent it, %v", got, want[:2])
	}
}

// Pipeline: The events read what was stored before.
func TestTheEventsReadWhatWasStoredBefore(t *testing.T) {
	t.Parallel()
	const (
		requested = `{"id":"1-1","tool":"delete_note","description":"Deletes a note.","arguments":{"path":"old.md"},"channel":"primary","address":"42"}`
		shown     = `{"id":"1-1","message_id":"7"}`
		decided   = `{"id":"1-1","status":"approved"}`
	)
	ctx := context.Background()
	j := journaltest.New()
	in := mustEvent(t, 0, inputReceived, inputData{Kind: kindMessage, Channel: "primary", Address: "42", Message: textOf(dialog.User, "delete old.md")})
	in.Origin = "primary:1"
	asked := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, asked, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, asked, modelReplied, repliedData{Message: textOf(dialog.Assistant, "Waiting."), Usage: dialog.Usage{InputTokens: 1, OutputTokens: 1}}))
	appendEvent(t, j, journal.Event{Turn: asked, Type: approvalRequested, Data: json.RawMessage(requested)})
	appendEvent(t, j, mustEvent(t, asked, turnFinished, finishedData{}))
	appendEvent(t, j, mustEvent(t, asked, answerDelivered, struct{}{}))
	appendEvent(t, j, journal.Event{Turn: asked, Type: approvalShown, Data: json.RawMessage(shown)})
	press := mustEvent(t, 0, inputReceived, inputData{Kind: kindApproval, Channel: "primary", Address: "42", ApprovalID: "1-1", Approved: true})
	press.Origin = "primary:2"
	pressed := appendEvent(t, j, press)
	appendEvent(t, j, mustEvent(t, pressed, turnStarted, struct{}{}))

	l := &ledger{log: discard, journal: j, wake: make(chan struct{}, 1)}
	l.state.kinds = map[kind]inputKind{kindMessage: {}, kindApproval: {start: (*state).addApprovalContext, seen: (*turn).approvalNotice}}
	if err := l.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	ap := l.state.approval("1-1")
	if ap == nil || !ap.shown || ap.messageID != "7" || ap.Tool != "delete_note" || ap.Description != "Deletes a note." ||
		string(ap.Arguments) != `{"path":"old.md"}` || ap.Channel != "primary" || ap.Address != "42" {
		t.Fatalf("the open approval is %+v, want 1-1 of delete_note shown as 7 at primary 42", ap)
	}
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	r := &approvals{channels: map[string]channel.Approvals{"primary": primary}, place: &place{channel: "primary", address: "42"}, ledger: l}
	if goOn, err := r.decide(ctx, pressed, ap, channel.ApprovalApproved); !goOn || err != nil {
		t.Fatalf("decide returned %v, %v", goOn, err)
	}
	if len(l.state.approvals) != 0 {
		t.Fatalf("%d approvals are open after approval.decided, want none", len(l.state.approvals))
	}
	decision := l.state.turn(pressed)
	want := approval.Pending{ID: "1-1", Tool: "delete_note", Description: "Deletes a note.", Arguments: json.RawMessage(`{"path":"old.md"}`)}
	if decision == nil || decision.decided == nil || !reflect.DeepEqual(decision.decided.Pending, want) || decision.decided.status != channel.ApprovalApproved {
		t.Fatalf("the turn of the press holds %+v, want %+v approved", decision, want)
	}

	again, err := r.requestEvents(asked, []approval.Pending{decision.decided.Pending})
	if err != nil {
		t.Fatal(err)
	}
	shownAgain := mustEvent(t, asked, approvalShown, approvalShownData{ID: ap.ID, MessageID: ap.messageID})
	decidedAgain := eventsOfType(t, j, approvalDecided)
	stored := []string{string(again[0].Data), string(shownAgain.Data), string(decidedAgain[0].Data)}
	if want := []string{requested, shown, decided}; !slices.Equal(stored, want) {
		t.Fatalf("the facts are stored as %q, want %q", stored, want)
	}
}
