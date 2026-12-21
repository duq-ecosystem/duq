package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// sentText records one channel.Send call.
type sentText struct {
	address string
	text    string
}

// shownCard records one channel.Approvals.SendApproval call.
type shownCard struct {
	address   string
	card      channel.ApprovalCard
	messageID string
}

// resolvedCard records one channel.Approvals.ResolveApproval call.
type resolvedCard struct {
	address   string
	messageID string
	status    channel.ApprovalStatus
}

// plainChannel implements channel.Channel without channel.Approvals.
type plainChannel struct {
	name string
	mu   sync.Mutex
	sent []sentText
}

func (c *plainChannel) Name() string { return c.name }

func (c *plainChannel) Receive(ctx context.Context, _ func(context.Context, channel.Inbound) error) error {
	<-ctx.Done()
	return nil
}

func (c *plainChannel) Send(_ context.Context, address, text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, sentText{address: address, text: text})
	return nil
}

func (c *plainChannel) Check(context.Context) error { return nil }

func (c *plainChannel) Sent() []sentText {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.sent)
}

// approvalChannel implements both channel.Channel and channel.Approvals.
type approvalChannel struct {
	plainChannel
	mu       sync.Mutex
	nextID   int
	cards    []shownCard
	resolved []resolvedCard
}

func (c *approvalChannel) SendApproval(_ context.Context, address string, card channel.ApprovalCard) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	msgID := fmt.Sprintf("msg-%d", c.nextID)
	c.cards = append(c.cards, shownCard{address: address, card: card, messageID: msgID})
	return msgID, nil
}

func (c *approvalChannel) ResolveApproval(_ context.Context, address, messageID string, status channel.ApprovalStatus) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resolved = append(c.resolved, resolvedCard{address: address, messageID: messageID, status: status})
	return nil
}

func (c *approvalChannel) Cards() []shownCard {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.cards)
}

func (c *approvalChannel) Resolved() []resolvedCard {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.resolved)
}

// stepEngine is a test implementation of engine.Engine that records received requests.
type stepEngine struct {
	mu       sync.Mutex
	requests []engine.Request
	run      func(ctx context.Context, req engine.Request) (engine.Reply, error)
}

func (e *stepEngine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	e.mu.Lock()
	e.requests = append(e.requests, req)
	e.mu.Unlock()
	if e.run == nil {
		return engine.Reply{
			Message: textOf(dialog.Assistant, "ok"),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}
	return e.run(ctx, req)
}

func (e *stepEngine) Close() error { return nil }

func (e *stepEngine) Requests() []engine.Request {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.requests)
}

// pairAccounts pairs the owner with the given accounts.
func pairAccounts(t *testing.T, accounts ...identity.Account) *identitytest.Identity {
	t.Helper()
	ids := identitytest.New()
	for _, acc := range accounts {
		if _, err := ids.PairOwner(t.Context(), acc); err != nil {
			t.Fatal(err)
		}
	}
	return ids
}

// deleteNoteProvider returns an in-memory tools provider offering delete_note with Consequences true.
func deleteNoteProvider(content string, isError bool, goErr error) *toolstest.Memory {
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:         "delete_note",
		Description:  "Deletes a note.",
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
		Consequences: true,
	}, func(context.Context, json.RawMessage) (tools.Result, error) {
		if goErr != nil {
			return tools.Result{}, goErr
		}
		return tools.Result{Content: content, IsError: isError}, nil
	})
	return mem
}

// eventOf decodes the first event matching typ and returns all matching events' raw data.
func eventsOfType(t *testing.T, j journal.Journal, typ string) []journal.Event {
	t.Helper()
	all, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []journal.Event
	for _, e := range all {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func TestStartFailsWhenDefaultChannelDoesNotImplementApprovals(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := &plainChannel{name: "plain"}
	ids := pairAccounts(t, identity.Account{Channel: "plain", ExternalID: "42", Address: "42"})
	a := newAgent(t, Parts{Engine: &stepEngine{}, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Gate: approval.NewGate(toolstest.New()), Channels: []channel.Channel{ch}})

	err := a.Start(context.Background())
	if err == nil || err.Error() != "the default channel plain does not support approvals" {
		t.Fatalf("Start returned %v, want %q", err, "the default channel plain does not support approvals")
	}
}

func TestGatedToolTurnRecordsRequestAndDeliversCardInDefaultChannel(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	secondary := &plainChannel{name: "secondary"}
	ids := pairAccounts(t,
		identity.Account{Channel: "primary", ExternalID: "10", Address: "prim-addr"},
		identity.Account{Channel: "secondary", ExternalID: "20", Address: "sec-addr"},
	)
	toolsMem := deleteNoteProvider("deleted", false, nil)
	eng := &stepEngine{run: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if req.Tools == nil {
			t.Fatal("engine.Request.Tools is nil, want gate view")
		}
		res, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"old.md"}`))
		if err != nil {
			return engine.Reply{}, err
		}
		if res.IsError {
			return engine.Reply{}, fmt.Errorf("unexpected tool error: %s", res.Content)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "Waiting."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary, secondary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, secondary, channel.Inbound{ID: "1", Sender: "20", Address: "sec-addr", Text: "delete old.md"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("delete_note was called %d times (%+v), want 0", len(got), got)
	}
	if got := secondary.Sent(); len(got) != 1 || got[0].address != "sec-addr" || got[0].text != "Waiting." {
		t.Fatalf("secondary received %+v, want Waiting. at sec-addr", got)
	}
	if got := primary.Sent(); len(got) != 0 {
		t.Fatalf("primary received unexpected text messages %+v", got)
	}
	cards := primary.Cards()
	if len(cards) != 1 || cards[0].address != "prim-addr" || cards[0].card.ID != "1-1" ||
		cards[0].card.Tool != "delete_note" || cards[0].card.Arguments != `{"path":"old.md"}` {
		t.Fatalf("primary received cards %+v, want 1-1 for delete_note at prim-addr", cards)
	}
	reqs := eventsOfType(t, j, approvalRequested)
	if len(reqs) != 1 {
		t.Fatalf("journal has %d approval.requested events, want 1", len(reqs))
	}
	var reqData approvalRequestedData
	if err := json.Unmarshal(reqs[0].Data, &reqData); err != nil {
		t.Fatal(err)
	}
	if reqData.ID != "1-1" || reqData.Channel != "primary" || reqData.Address != "prim-addr" ||
		reqData.Tool != "delete_note" || string(reqData.Arguments) != `{"path":"old.md"}` {
		t.Fatalf("approval.requested holds %+v, want primary/prim-addr delete_note", reqData)
	}
	shown := eventsOfType(t, j, approvalShown)
	if len(shown) != 1 {
		t.Fatalf("journal has %d approval.shown events, want 1", len(shown))
	}
	var shownData approvalShownData
	if err := json.Unmarshal(shown[0].Data, &shownData); err != nil {
		t.Fatal(err)
	}
	if shownData.ID != "1-1" || shownData.MessageID != cards[0].messageID {
		t.Fatalf("approval.shown holds %+v, want id 1-1 and message %q", shownData, cards[0].messageID)
	}
}

func TestACallOfAToolWithConsequencesBecomesItsPendingApproval(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "10", Address: "prim-addr"})
	toolsMem := toolstest.New()
	toolsMem.Add(tools.Tool{Name: "a_x", Description: "Does x", Consequences: true, Deferred: true, Group: "a"}, nil)
	eng := &stepEngine{run: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		res, err := req.Tools.Call(ctx, "tool_call", json.RawMessage(`{"name":"a_x","arguments":{"q":1}}`))
		if err != nil {
			return engine.Reply{}, err
		}
		if res.IsError {
			return engine.Reply{}, fmt.Errorf("unexpected tool error: %s", res.Content)
		}
		return engine.Reply{Message: textOf(dialog.Assistant, "Waiting."), Usage: dialog.Usage{InputTokens: 1, OutputTokens: 1}}, nil
	}}
	discover := func(p tools.Provider) tools.Provider {
		return discovery.New(p, discovery.Limits{Search: 5, Listing: 4096})
	}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Tools: discover, Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "1", Sender: "10", Address: "prim-addr", Text: "do x"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	reqs := eventsOfType(t, j, approvalRequested)
	if len(reqs) != 1 {
		t.Fatalf("journal has %d approval.requested events, want 1", len(reqs))
	}
	var reqData approvalRequestedData
	if err := json.Unmarshal(reqs[0].Data, &reqData); err != nil {
		t.Fatal(err)
	}
	if reqData.Tool != "a_x" || string(reqData.Arguments) != `{"q":1}` {
		t.Fatalf("approval.requested holds %+v, want a_x with {\"q\":1}", reqData)
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("a_x was called %+v, want no call", got)
	}
}

func TestUnsentConfirmationCardIsSentAfterRestart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)

	in := mustEvent(t, 0, inputReceived, inputData{
		Kind:    kindMessage,
		Channel: "primary",
		Address: "42",
		Message: textOf(dialog.User, "delete old.md"),
	})
	in.Origin = "primary:1"
	seq := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: textOf(dialog.Assistant, "Waiting."),
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, approvalRequested, approvalRequestedData{
		ID:          "1-1",
		Channel:     "primary",
		Address:     "42",
		Tool:        "delete_note",
		Description: "Deletes a note.",
		Arguments:   json.RawMessage(`{"path":"old.md"}`),
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	appendEvent(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))

	a := newAgent(t, Parts{Engine: &stepEngine{}, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	if got := primary.Sent(); len(got) != 0 {
		t.Fatalf("text answer was re-sent on restart: %+v", got)
	}
	cards := primary.Cards()
	if len(cards) != 1 || cards[0].card.ID != "1-1" || cards[0].address != "42" {
		t.Fatalf("cards sent = %+v, want one card 1-1 to 42", cards)
	}
	if got := eventsOfType(t, j, approvalShown); len(got) != 1 {
		t.Fatalf("approval.shown count = %d, want 1", len(got))
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool provider called %d times, want 0", len(got))
	}
	if len(a.ledger.state.open) != 0 {
		t.Fatalf("open turns after delivering unsent card = %d, want 0", len(a.ledger.state.open))
	}
}

func TestGatedToolTurnWithSilentAnswerStillSendsCard(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	eng := &stepEngine{run: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"old.md"}`)); err != nil {
			return engine.Reply{}, err
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, silence),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "1", Sender: "42", Address: "42", Text: "delete"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	if got := eventsOfType(t, j, answerWithheld); len(got) != 1 {
		t.Fatalf("answer.withheld count = %d, want 1", len(got))
	}
	if got := primary.Cards(); len(got) != 1 {
		t.Fatalf("cards sent = %d, want 1", len(got))
	}
	if got := eventsOfType(t, j, approvalShown); len(got) != 1 {
		t.Fatalf("approval.shown count = %d, want 1", len(got))
	}
	if len(a.ledger.state.open) != 0 {
		t.Fatalf("open turns = %d, want 0", len(a.ledger.state.open))
	}
}

func TestGatedToolTurnWithEngineFailureRecordsNoApproval(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	eng := &stepEngine{run: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"old.md"}`)); err != nil {
			return engine.Reply{}, err
		}
		return engine.Reply{}, errors.New("boom")
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "1", Sender: "42", Address: "42", Text: "delete"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	if got := eventsOfType(t, j, approvalRequested); len(got) != 0 {
		t.Fatalf("approval.requested count = %d, want 0", len(got))
	}
	if got := primary.Cards(); len(got) != 0 {
		t.Fatalf("cards sent = %d, want 0", len(got))
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool calls = %d, want 0", len(got))
	}
}

func TestApprovalPressIsRecordedWithItsKind(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	a := newAgent(t, Parts{Engine: &stepEngine{}, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolstest.New()), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "99",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil || len(events) != 1 || events[0].Type != inputReceived || events[0].Origin != "primary:99" {
		t.Fatalf("journal holds %+v (%v), want one input.received with origin primary:99", events, err)
	}
	var data struct {
		Kind       string `json:"kind"`
		Channel    string `json:"channel"`
		Address    string `json:"address"`
		ApprovalID string `json:"approval_id"`
		Approved   bool   `json:"approved"`
	}
	if err := json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.Kind != "approval" || data.Channel != "primary" || data.Address != "42" || data.ApprovalID != "1-1" || !data.Approved {
		t.Fatalf("input.received data = %+v, want kind=approval channel=primary address=42 approval_id=1-1 approved=true", data)
	}
}

func seedOpenApproval(t *testing.T, j journal.Journal, id, args, msgID string) {
	t.Helper()
	in := mustEvent(t, 0, inputReceived, inputData{
		Kind:    kindMessage,
		Channel: "primary",
		Address: "42",
		Message: textOf(dialog.User, "please act"),
	})
	in.Origin = "primary:seed-" + id
	seq := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: textOf(dialog.Assistant, "Waiting."),
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, approvalRequested, approvalRequestedData{
		ID:          id,
		Channel:     "primary",
		Address:     "42",
		Tool:        "delete_note",
		Description: "Deletes a note.",
		Arguments:   json.RawMessage(args),
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	appendEvent(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))
	if msgID != "" {
		appendEvent(t, j, mustEvent(t, seq, approvalShown, approvalShownData{ID: id, MessageID: msgID}))
	}
}

func TestStrangersButtonPressIsRefusedBeforeJournal(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")
	before := types(t, j)

	a := newAgent(t, Parts{Engine: &stepEngine{}, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "10",
		Sender:   "99",
		Address:  "99",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	if after := types(t, j); !slices.Equal(after, before) {
		t.Fatalf("journal changed after stranger press: got %v, want %v", after, before)
	}
	if got := primary.Sent(); len(got) != 0 {
		t.Fatalf("stranger button press sent text %+v, want none", got)
	}
	if got := a.ledger.state.approval("1-1"); got == nil {
		t.Fatal("approval 1-1 did not remain open")
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool provider called %d times, want 0", len(got))
	}
}

func TestPressingApproveExecutesFrozenArgumentsAndAnswers(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("removed old.md", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := "[approved tool delete_note ({\"path\":\"old.md\"}): executed]\nremoved old.md"
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "Done."),
			Usage:   dialog.Usage{InputTokens: 2, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "10",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	resolved := primary.Resolved()
	if len(resolved) != 1 || resolved[0] != (resolvedCard{address: "42", messageID: "msg-1", status: channel.ApprovalApproved}) {
		t.Fatalf("resolved cards = %+v, want approved msg-1 at 42", resolved)
	}
	calls := toolsMem.Calls()
	if len(calls) != 1 || calls[0].Name != "delete_note" || string(calls[0].Arguments) != `{"path":"old.md"}` {
		t.Fatalf("tool calls = %+v, want one delete_note with frozen args", calls)
	}
	decided := eventsOfType(t, j, approvalDecided)
	if len(decided) != 1 {
		t.Fatalf("approval.decided count = %d, want 1", len(decided))
	}
	var dd approvalDecidedData
	if err := json.Unmarshal(decided[0].Data, &dd); err != nil {
		t.Fatal(err)
	}
	if dd.ID != "1-1" || dd.Status != channel.ApprovalApproved {
		t.Fatalf("approval.decided = %+v, want id=1-1 approved", dd)
	}
	executed := eventsOfType(t, j, toolExecuted)
	if len(executed) != 1 {
		t.Fatalf("tool.executed count = %d, want 1", len(executed))
	}
	var td toolExecutedData
	if err := json.Unmarshal(executed[0].Data, &td); err != nil {
		t.Fatal(err)
	}
	if td.ID != "1-1" || td.Tool != "delete_note" || td.Content != "removed old.md" || td.IsError {
		t.Fatalf("tool.executed = %+v, want 1-1 delete_note removed old.md is_error=false", td)
	}
	if got := primary.Sent(); len(got) != 1 || got[0].address != "42" || got[0].text != "Done." {
		t.Fatalf("sent = %+v, want Done. to 42", got)
	}
}

func TestPendingApprovalNeverExpiresOverTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := journaltest.New()
		primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
		ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
		toolsMem := deleteNoteProvider("deleted", false, nil)
		seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

		a := newAgent(t, Parts{Engine: &stepEngine{run: func(_ context.Context, _ engine.Request) (engine.Reply, error) {
			return engine.Reply{
				Message: textOf(dialog.Assistant, "Deleted after 30 days."),
				Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
			}, nil
		}}, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})

		runCtx, stopRun := context.WithCancel(t.Context())
		defer stopRun()
		if err := a.Start(runCtx); err != nil {
			t.Fatal(err)
		}
		// Drain the start greeting before running so no version turn closes or alters state during the test.
		select {
		case <-a.greeting:
		default:
		}
		done := make(chan error, 1)
		go func() { done <- a.Run(runCtx) }()
		synctest.Wait()

		start := time.Now()
		waitCtx, cancelWait := context.WithTimeout(t.Context(), 30*24*time.Hour)
		defer cancelWait()
		<-waitCtx.Done()
		if elapsed := time.Since(start); elapsed < 30*24*time.Hour {
			t.Fatalf("synthetic clock elapsed %v, want at least 30 days", elapsed)
		}
		if err := a.intake.accept(runCtx, primary, channel.Inbound{
			ID:       "20",
			Sender:   "42",
			Address:  "42",
			Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
		}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		stopRun()
		if err := <-done; err != nil {
			t.Fatal(err)
		}

		calls := toolsMem.Calls()
		if len(calls) != 1 || calls[0].Name != "delete_note" || string(calls[0].Arguments) != `{"path":"old.md"}` {
			t.Fatalf("tool calls = %+v, want one delete_note with frozen args", calls)
		}
		if got := primary.Sent(); len(got) != 1 || got[0].text != "Deleted after 30 days." {
			t.Fatalf("sent = %+v, want follow-up answer after 30 days", got)
		}
	})
}

func TestRestartAfterToolExecutionDoesNotRunToolTwice(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("should not run", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	in := mustEvent(t, 0, inputReceived, inputData{
		Kind:       kindApproval,
		Channel:    "primary",
		Address:    "42",
		ApprovalID: "1-1",
		Approved:   true,
	})
	in.Origin = "primary:10"
	seq := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, seq, approvalDecided, approvalDecidedData{ID: "1-1", Status: channel.ApprovalApproved}))
	appendEvent(t, j, mustEvent(t, seq, toolExecuted, toolExecutedData{
		ID:      "1-1",
		Tool:    "delete_note",
		Content: "already deleted",
		IsError: false,
	}))

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := "[approved tool delete_note ({\"path\":\"old.md\"}): executed]\nalready deleted"
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "All set."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool provider called %d times on resume, want 0", len(got))
	}
	if got := primary.Sent(); len(got) != 1 || got[0].text != "All set." {
		t.Fatalf("sent = %+v, want one All set.", got)
	}
}

func TestRestartAfterTurnStartedAndToolExecutedUsesStoredResult(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("should not run", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	in := mustEvent(t, 0, inputReceived, inputData{
		Kind:       kindApproval,
		Channel:    "primary",
		Address:    "42",
		ApprovalID: "1-1",
		Approved:   true,
	})
	in.Origin = "primary:10"
	seq := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, approvalDecided, approvalDecidedData{ID: "1-1", Status: channel.ApprovalApproved}))
	appendEvent(t, j, mustEvent(t, seq, toolExecuted, toolExecutedData{
		ID:      "1-1",
		Tool:    "delete_note",
		Content: "stored outcome",
		IsError: false,
	}))

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := "[approved tool delete_note ({\"path\":\"old.md\"}): executed]\nstored outcome"
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "Resumed."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool provider called %d times, want 0", len(got))
	}
	if got := len(eng.Requests()); got != 1 {
		t.Fatalf("engine called %d times, want 1", got)
	}
	if got := primary.Sent(); len(got) != 1 || got[0].text != "Resumed." {
		t.Fatalf("sent = %+v, want Resumed.", got)
	}
}

func TestPressingRejectClearsCardAndNeverRunsTool(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("should not run", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := `[rejected tool delete_note ({"path":"old.md"}): the owner declined this action]`
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "Understood."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "11",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: false},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	resolved := primary.Resolved()
	if len(resolved) != 1 || resolved[0] != (resolvedCard{address: "42", messageID: "msg-1", status: channel.ApprovalRejected}) {
		t.Fatalf("resolved cards = %+v, want rejected msg-1 at 42", resolved)
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool provider called %d times, want 0", len(got))
	}
	decided := eventsOfType(t, j, approvalDecided)
	if len(decided) != 1 {
		t.Fatalf("approval.decided count = %d, want 1", len(decided))
	}
	var dd approvalDecidedData
	if err := json.Unmarshal(decided[0].Data, &dd); err != nil {
		t.Fatal(err)
	}
	if dd.ID != "1-1" || dd.Status != channel.ApprovalRejected {
		t.Fatalf("approval.decided = %+v, want rejected", dd)
	}
	if got := primary.Sent(); len(got) != 1 || got[0].text != "Understood." {
		t.Fatalf("sent = %+v, want Understood.", got)
	}
}

func TestSecondButtonPressOnDecidedApprovalDoesNothing(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"10", "11"} {
		if err := a.intake.accept(ctx, primary, channel.Inbound{
			ID:       id,
			Sender:   "42",
			Address:  "42",
			Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.ledger.refresh(ctx); err != nil {
			t.Fatal(err)
		}
		if err := a.turns.advance(ctx); err != nil {
			t.Fatal(err)
		}
	}

	if got := toolsMem.Calls(); len(got) != 1 {
		t.Fatalf("tool provider called %d times, want 1 (only first press)", len(got))
	}
	if got := len(eng.Requests()); got != 1 {
		t.Fatalf("engine called %d times, want 1 (only first press)", got)
	}
	if got := eventsOfType(t, j, answerWithheld); len(got) != 1 {
		t.Fatalf("answer.withheld count = %d, want 1 for duplicate press", len(got))
	}
}

func TestUnknownApprovalIDDoesNothing(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	eng := &stepEngine{}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "10",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "999-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool calls = %d, want 0", len(got))
	}
	if got := len(eng.Requests()); got != 0 {
		t.Fatalf("engine calls = %d, want 0", got)
	}
	if got := eventsOfType(t, j, answerWithheld); len(got) != 1 {
		t.Fatalf("answer.withheld count = %d, want 1", len(got))
	}
}

func TestNewMessageClearsOldCardAndTellsModelOwnerDidNotAnswer(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := "[unanswered approval for delete_note ({\"path\":\"old.md\"}): the owner sent a new message without answering the confirmation prompt; the action did not run]\nactually wait, what is inside old.md?"
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "Let me check."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "20", Sender: "42", Address: "42", Text: "actually wait, what is inside old.md?"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	resolved := primary.Resolved()
	if len(resolved) != 1 || resolved[0] != (resolvedCard{address: "42", messageID: "msg-1", status: channel.ApprovalUnanswered}) {
		t.Fatalf("resolved cards = %+v, want unanswered msg-1 at 42", resolved)
	}
	decided := eventsOfType(t, j, approvalDecided)
	if len(decided) != 1 {
		t.Fatalf("approval.decided count = %d, want 1", len(decided))
	}
	var dd approvalDecidedData
	if err := json.Unmarshal(decided[0].Data, &dd); err != nil {
		t.Fatal(err)
	}
	if dd.ID != "1-1" || dd.Status != channel.ApprovalUnanswered {
		t.Fatalf("approval.decided = %+v, want unanswered", dd)
	}
	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool calls = %d, want 0", len(got))
	}
	if got := primary.Sent(); len(got) != 1 || got[0].text != "Let me check." {
		t.Fatalf("sent = %+v, want Let me check.", got)
	}
}

func TestPressingApproveOnCardClosedByLaterMessageNeverRunsTool(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "20", Sender: "42", Address: "42", Text: "never mind"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	beforeEngine := len(eng.Requests())

	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "21",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}

	if got := toolsMem.Calls(); len(got) != 0 {
		t.Fatalf("tool calls = %d, want 0", len(got))
	}
	if got := len(eng.Requests()); got != beforeEngine {
		t.Fatalf("engine called %d times after stale press, want %d", got, beforeEngine)
	}
	if got := eventsOfType(t, j, answerWithheld); len(got) != 1 {
		t.Fatalf("answer.withheld count = %d, want 1", len(got))
	}
}

func TestPressingApproveWhenToolReturnsGoErrorFailsTurn(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("", false, errors.New("disk offline"))
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "10",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(eng.Requests()); got != 0 {
		t.Fatalf("engine called %d times on tool Go error, want 0", got)
	}
	if got := primary.Sent(); len(got) != 1 || got[0].text != "Turn failed: disk offline" {
		t.Fatalf("sent = %+v, want Turn failed: disk offline", got)
	}
}

func TestPressingApproveWhenToolReturnsIsErrorFormatsErrorNotice(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("not found", true, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"old.md"}`, "msg-1")

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := "[approved tool delete_note ({\"path\":\"old.md\"}): error]\nnot found"
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "Could not delete it."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{
		ID:       "10",
		Sender:   "42",
		Address:  "42",
		Approval: &channel.ApprovalPress{ID: "1-1", Approved: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	if got := primary.Sent(); len(got) != 1 || got[0].text != "Could not delete it." {
		t.Fatalf("sent = %+v, want Could not delete it.", got)
	}
}

func TestMultipleOpenApprovalsClosedInOrderBeforeCommandAndText(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	toolsMem := deleteNoteProvider("deleted", false, nil)
	seedOpenApproval(t, j, "1-1", `{"path":"a.md"}`, "msg-1")
	seedOpenApproval(t, j, "2-1", `{"path":"b.md"}`, "msg-2")

	eng := &stepEngine{run: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		want := "[unanswered approval for delete_note ({\"path\":\"a.md\"}): the owner sent a new message without answering the confirmation prompt; the action did not run]\n" +
			"[unanswered approval for delete_note ({\"path\":\"b.md\"}): the owner sent a new message without answering the confirmation prompt; the action did not run]\n" +
			"[command /status]\n/status"
		if last != want {
			t.Errorf("model received %q, want %q", last, want)
		}
		return engine.Reply{
			Message: textOf(dialog.Assistant, "All quiet."),
			Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
		}, nil
	}}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(toolsMem), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "30", Sender: "42", Address: "42", Text: "/status", Command: "status"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	resolved := primary.Resolved()
	if len(resolved) != 2 || resolved[0].messageID != "msg-1" || resolved[1].messageID != "msg-2" {
		t.Fatalf("resolved = %+v, want msg-1 then msg-2", resolved)
	}
}

func TestCompactionPassesNilTools(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	primary := &approvalChannel{plainChannel: plainChannel{name: "primary"}}
	ids := pairAccounts(t, identity.Account{Channel: "primary", ExternalID: "42", Address: "42"})
	in := mustEvent(t, 0, inputReceived, inputData{Kind: kindMessage, Channel: "primary", Address: "42", Message: textOf(dialog.User, "first")})
	in.Origin = "primary:1"
	seq := appendEvent(t, j, in)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: textOf(dialog.Assistant, "one"),
		Usage:   dialog.Usage{InputTokens: 200, OutputTokens: 50},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	appendEvent(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))

	eng := &stepEngine{}
	a := newAgent(t, Parts{Engine: eng, Journal: j, Identity: ids, Limits: Limits{Tokens: 100, KeepTurns: 0}, Version: current, DefaultChannel: primary.Name(), Gate: approval.NewGate(deleteNoteProvider("ok", false, nil)), Channels: []channel.Channel{primary}})
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.intake.accept(ctx, primary, channel.Inbound{ID: "2", Sender: "42", Address: "42", Text: "second"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.turns.advance(ctx); err != nil {
		t.Fatal(err)
	}
	reqs := eng.Requests()
	if len(reqs) != 2 {
		t.Fatalf("engine called %d times, want 2 (compact + step)", len(reqs))
	}
	if reqs[0].Tools != nil {
		t.Fatal("compaction request carried non-nil Tools")
	}
	if reqs[1].Tools == nil {
		t.Fatal("regular step request carried nil Tools")
	}
}

func TestTheSystemTextNamesToolsAndUnansweredApprovals(t *testing.T) {
	t.Parallel()
	text := system()
	for _, want := range []string{
		"Use only the tools offered in the call",
		"asks for your owner's confirmation",
		"[unanswered approval for ...]",
		"the action did not run",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("system() missing %q:\n%s", want, text)
		}
	}
}

// Pipeline: A requested approval keeps its keys in the journal.
func TestApprovalRequestedKeepsItsKeys(t *testing.T) {
	t.Parallel()
	e, err := event(1, approvalRequested, approvalRequestedData{
		Pending: approval.Pending{ID: "1-1", Tool: "delete_note", Description: "Deletes a note.", Arguments: json.RawMessage(`{"path":"old.md"}`)},
		Channel: "primary",
		Address: "42",
	})
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(e.Data, &keys); err != nil {
		t.Fatal(err)
	}
	got := slices.Sorted(maps.Keys(keys))
	want := []string{"address", "arguments", "channel", "description", "id", "tool"}
	if !slices.Equal(got, want) {
		t.Fatalf("approval.requested holds the keys %v, want %v", got, want)
	}
}
