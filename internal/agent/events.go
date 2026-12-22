package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// The types of the events, kept in the append-only journal (A-6).
const (
	// The events of a turn, in the order a delivered answer leaves them.
	inputReceived = "input.received"
	turnStarted   = "turn.started"
	modelReplied  = "model.replied"
	turnFinished  = "turn.finished"
	// answerPart follows each sent message of an answer that has a later one: their count is the message to continue
	// from.
	answerPart = "answer.part"
	// answerUndelivered closes a turn whose answer could not be sent, with the reason.
	answerUndelivered = "answer.undelivered"
	answerDelivered   = "answer.delivered"
	// answerWithheld closes a turn whose answer sends nothing: nothing was sent.
	answerWithheld = "answer.withheld"
	// contextCompacted records a summary of the conversation, made before the model call of the turn it names.
	contextCompacted = "context.compacted"
	// ownerGreeted recorded the fixed greeting of the owner through a channel, which earlier versions sent; journals
	// written by them hold it, and it changes nothing.
	ownerGreeted = "owner.greeted"
	// The events of an approval lifecycle.
	approvalRequested = "approval.requested"
	approvalShown     = "approval.shown"
	approvalDecided   = "approval.decided"
	// toolStarted precedes the run of an approved call: without its tool.executed after it, the call was cut off.
	toolStarted  = "tool.started"
	toolExecuted = "tool.executed"
)

// versionOrigin begins the origin of the input of a version, followed by the version.
const versionOrigin = "version:"

// kind is what an input is.
type kind string

// The kinds of input: a person's message through a channel, the core's own notice that it came up on a version, and
// the owner's press on an approval card.
const (
	kindMessage  kind = "message"
	kindVersion  kind = "version"
	kindApproval kind = "approval"
)

// inputKind is everything the fold and the turns do differently for the kinds of input. The entries of inputKinds name
// its parts in order, without field names, so the compiler refuses an entry that leaves one out.
type inputKind struct {
	// received takes what the input.received e tells the state beyond the turn it opens.
	received func(s *state, e journal.Event)
	// text returns what the owner is sent of the finished turn that did not fail, and whether anything is sent.
	text func(t *turn) (string, bool)
	// start records the turn.started of the turn.
	start func(s *state, t *turn)
	// seen returns the message of the turn as the model sees it.
	seen func(t *turn) dialog.Message
	// before is what precedes the step of the turn, done by the approvals r; it may finish the turn.
	before func(r *approvals, ctx context.Context, t *turn) error
}

// inputKinds returns the table of the kinds of input, which New gives the state: a variable of the package could not
// hold it, as its parts lead back to the fold that reads it.
func inputKinds() map[kind]inputKind {
	return map[kind]inputKind{
		kindMessage:  {(*state).nothingBeyond, (*turn).modelAnswer, (*state).see, (*turn).messageSeen, (*approvals).closeUnanswered},
		kindVersion:  {(*state).greeted, (*turn).modelAnswer, (*state).see, (*turn).messageSeen, (*approvals).nothingBefore},
		kindApproval: {(*state).nothingBeyond, (*turn).approvalAnswer, (*state).seeDecision, (*turn).approvalNotice, (*approvals).prepare},
	}
}

// inputData is the data of an input.received.
type inputData struct {
	Kind    kind   `json:"kind"`
	Channel string `json:"channel"`
	Address string `json:"address"`
	User    string `json:"user"`
	// Command is the name of the command of the messenger the message begins with; empty for none, and for an input
	// of a journal written before inputs kept it.
	Command    string         `json:"command,omitempty"`
	ApprovalID string         `json:"approval_id,omitempty"`
	Approved   bool           `json:"approved,omitempty"`
	Message    dialog.Message `json:"message"`
}

// repliedData is the data of a model.replied.
type repliedData struct {
	Message dialog.Message `json:"message"`
	Usage   dialog.Usage   `json:"usage"`
	Session string         `json:"session"`
}

// compactedData is the data of a context.compacted: the summary of the turns up to the one whose input.received has
// the seq Through, and the usage of the summarising call.
type compactedData struct {
	Summary string       `json:"summary"`
	Through int64        `json:"through"`
	Usage   dialog.Usage `json:"usage"`
}

// finishedData is the data of a turn.finished; Error is empty when the model answered.
type finishedData struct {
	Error string `json:"error,omitempty"`
}

// undeliveredData is the data of an answer.undelivered: why the answer could not be sent.
type undeliveredData struct {
	Error string `json:"error"`
}

// noData is the data of a turn.started, an answer.part, an answer.delivered and an answer.withheld: nothing.
type noData struct{}

// approvalRequestedData is the data of an approval.requested event: the pending call and where its card is shown.
type approvalRequestedData struct {
	ID          string          `json:"id"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	Arguments   json.RawMessage `json:"arguments"`
	Channel     string          `json:"channel"`
	Address     string          `json:"address"`
}

// approvalShownData is the data of an approval.shown event.
type approvalShownData struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
}

// decision is how an approval was decided, as an approval.decided keeps it.
type decision string

// The decisions of an approval: by the owner's press, left unanswered by the owner's next message, or closed because
// its card could not be shown.
const (
	approved   decision = "approved"
	rejected   decision = "rejected"
	unanswered decision = "unanswered"
	unshown    decision = "unshown"
)

// approvalDecidedData is the data of an approval.decided event; Error is why the card of an unshown one could not be
// shown.
type approvalDecidedData struct {
	ID     string   `json:"id"`
	Status decision `json:"status"`
	Error  string   `json:"error,omitempty"`
}

// toolStartedData is the data of a tool.started event.
type toolStartedData struct {
	ID string `json:"id"`
}

// toolExecutedData is the data of a tool.executed event.
type toolExecutedData struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Content string `json:"content"`
	IsError bool   `json:"is_error"`
}

// record is an event of a turn before it is marshalled: its type and its data.
type record struct {
	eventType string
	data      any
}

// on returns the handler of the events of an open turn whose data is a T: it decodes the data and has handle take it.
func on[T any](handle func(*state, *turn, T) error) func(*state, *turn, journal.Event) error {
	return func(s *state, t *turn, e journal.Event) error {
		var d T
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return err
		}
		return handle(s, t, d)
	}
}

// turn is what the journal says about one open turn: one whose answer is not delivered or withheld yet, or one of
// whose requested approvals is not shown yet.
type turn struct {
	seq    int64
	origin string
	input  inputData
	// kind is the entry of the kind of its input in the table of kinds.
	kind    inputKind
	started bool
	// answer is the text of the model's message once it replied.
	answer string
	// failure is the cause of a failed turn.
	failure  string
	finished bool
	// parts is the count of the messages of its answer that were sent and have a later one.
	parts    int
	answered bool
	// owed are the approvals it requested whose cards are not shown yet, in order.
	owed []*openApproval
	// decided is the approval the press of a turn of an approval decided, as status; nil before.
	decided *openApproval
	status  decision
	// called is whether its approved call was started.
	called     bool
	executed   *toolExecutedData
	unanswered []*openApproval
}

// openApproval holds a pending approval folded from approval.requested until it is decided.
type openApproval struct {
	approvalRequestedData
	messageID string
}

// text is what the owner is sent once the turn has finished, and whether anything is sent.
func (t *turn) text() (string, bool) {
	if t.failure != "" {
		return "Turn failed: " + t.failure, true
	}
	return t.kind.text(t)
}

// modelAnswer returns what the owner is sent of the model's answer of the turn.
func (t *turn) modelAnswer() (string, bool) { return shown(t.answer) }

// approvalAnswer returns what the owner is sent of a finished turn of an approval: nothing when the approval was no
// longer pending and the turn ended without a step, else the model's answer.
func (t *turn) approvalAnswer() (string, bool) {
	if t.decided == nil {
		return "", false
	}
	return t.modelAnswer()
}

// state is the view of the journal the runner works from.
type state struct {
	// kinds is the table of the kinds of input.
	kinds map[kind]inputKind
	// last is the seq of the last event read.
	last int64
	// open holds the turns without answer.delivered or answer.withheld, or with a requested approval not shown, in
	// seq order.
	open []*turn
	// context holds the user message of every started turn as the model sees it, the model message of every
	// model.replied and, for a failed turn, what the owner was told as a message of the assistant, of the turns the
	// summary does not reach.
	context []entry
	// summary is the summary of the latest context.compacted.
	summary string
	// session is the engine session of the latest model.replied after the latest context.compacted and the latest
	// failed turn.
	session string
	// size is the size of the context: the token counts of the latest model.replied after the latest
	// context.compacted.
	size int64
	// lastVersion is the version of the latest input.received of the kind version: the last one greeted.
	lastVersion string
	// approvals holds the still-undecided approval requests in journal order.
	approvals []*openApproval
}

// next returns the first open turn; nil for none.
func (s *state) next() *turn {
	if len(s.open) == 0 {
		return nil
	}
	return s.open[0]
}

// lastGreeted returns the last version greeted; empty for none.
func (s *state) lastGreeted() string { return s.lastVersion }

// pending returns the still-undecided approvals in journal order.
func (s *state) pending() []*openApproval { return slices.Clone(s.approvals) }

// approval returns the still-undecided approval of the id; nil for none.
func (s *state) approval(id string) *openApproval {
	for _, ap := range s.approvals {
		if ap.ID == id {
			return ap
		}
	}
	return nil
}

// turn returns the open turn whose input.received has the seq.
func (s *state) turn(seq int64) *turn {
	for _, t := range s.open {
		if t.seq == seq {
			return t
		}
	}
	return nil
}

// fold applies the events, read in order, to the state.
func (s *state) fold(events []journal.Event) error {
	for _, e := range events {
		if err := s.apply(e); err != nil {
			return fmt.Errorf("event %d: %w", e.Seq, err)
		}
		s.last = e.Seq
	}
	return nil
}

func (s *state) apply(e journal.Event) error {
	switch e.Type {
	case inputReceived:
		return s.received(e)
	case ownerGreeted:
		return nil
	}
	t := s.turn(e.Turn)
	if t == nil {
		return fmt.Errorf("turn %d is not open", e.Turn)
	}
	handle, ok := turnEvents[e.Type]
	if !ok {
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	if err := handle(s, t, e); err != nil {
		return fmt.Errorf("%s: %w", e.Type, err)
	}
	return nil
}

// turnEvents are the handlers of the events of an open turn by their type.
var turnEvents = map[string]func(*state, *turn, journal.Event) error{ //nolint:gochecknoglobals // the table of the fold: a map cannot be a constant.
	turnStarted:       on((*state).start),
	contextCompacted:  on((*state).compact),
	modelReplied:      on((*state).reply),
	turnFinished:      on((*state).finish),
	answerPart:        on((*state).part),
	answerUndelivered: on((*state).undelivered),
	answerDelivered:   on((*state).answered),
	answerWithheld:    on((*state).answered),
	approvalRequested: on((*state).requested),
	approvalShown:     on((*state).cardShown),
	approvalDecided:   on((*state).decided),
	toolStarted:       on((*state).called),
	toolExecuted:      on((*state).executed),
}

// received opens the turn of the input.received e with the entry of its kind, and has the kind take the rest.
func (s *state) received(e journal.Event) error {
	t := &turn{seq: e.Seq, origin: e.Origin}
	if err := json.Unmarshal(e.Data, &t.input); err != nil {
		return err
	}
	k, ok := s.kinds[t.input.Kind]
	if !ok {
		return fmt.Errorf("unknown input kind %q", t.input.Kind)
	}
	t.kind = k
	s.open = append(s.open, t)
	k.received(s, e)
	return nil
}

// nothingBeyond takes nothing from an input.received beyond the turn it opens.
func (*state) nothingBeyond(journal.Event) {}

// greeted takes the last greeted version from the input.received e of a version.
func (s *state) greeted(e journal.Event) {
	s.lastVersion = strings.TrimPrefix(e.Origin, versionOrigin)
}

// start records the turn.started of the turn t by its kind.
func (s *state) start(t *turn, _ noData) error {
	t.started = true
	t.kind.start(s, t)
	return nil
}

// see puts the message of the turn t as the model sees it into the context.
func (s *state) see(t *turn) {
	s.context = append(s.context, entry{turn: t.seq, message: t.kind.seen(t)})
}

// seeDecision puts the notice of the decision of the turn t of a press into the context; a press on an approval no
// longer open puts nothing.
func (s *state) seeDecision(t *turn) {
	if t.decided != nil {
		s.see(t)
	}
}

// part records the answer.part of the turn t.
func (*state) part(t *turn, _ noData) error {
	t.parts++
	return nil
}

// undelivered records the answer.undelivered of the turn t, which closes it as an answer does, and tells the model
// how many of its messages arrived and why the next did not.
func (s *state) undelivered(t *turn, d undeliveredData) error {
	s.tell(t, fmt.Sprintf("[undelivered answer: %d of its messages reached the owner before the send failed: %s]", t.parts, d.Error))
	return s.answered(t, noData{})
}

// tell puts the notice into the context as a user message of the turn t, and ends the engine session: an adapter with a
// session gives its runtime only the latest message, so a notice in an older place would not be read.
func (s *state) tell(t *turn, notice string) {
	s.context = append(s.context, entry{turn: t.seq, message: dialog.TextMessage(dialog.User, notice)})
	s.session = ""
}

// answered records the answer.delivered or answer.withheld of the turn t.
func (s *state) answered(t *turn, _ noData) error {
	t.answered = true
	s.closeIfComplete(t)
	return nil
}

// closeIfComplete closes the turn t once its answer is delivered or withheld and every approval it requested is
// shown.
func (s *state) closeIfComplete(t *turn) {
	if !t.answered || len(t.owed) > 0 {
		return
	}
	s.open = slices.DeleteFunc(s.open, func(o *turn) bool { return o == t })
}

// finish records the turn.finished of the turn t. A started turn that failed puts what the owner is told into the
// context as a message of the assistant, so that the model does not answer its message in a later turn; and a failed
// turn ends the engine session, which may hold that message unanswered, so that the next call builds one from the
// context.
func (s *state) finish(t *turn, d finishedData) error {
	t.failure, t.finished = d.Error, true
	if t.failure == "" {
		return nil
	}
	s.session = ""
	if t.started {
		told, _ := t.text()
		s.context = append(s.context, entry{turn: t.seq, message: dialog.TextMessage(dialog.Assistant, told)})
	}
	return nil
}

// compact replaces the turns a context.compacted summarises by its summary, and starts a new engine session and size.
func (s *state) compact(_ *turn, d compactedData) error {
	s.summary, s.session, s.size = d.Summary, "", 0
	s.context = slices.DeleteFunc(s.context, func(c entry) bool { return c.turn <= d.Through })
	return nil
}

// reply records the model.replied of the turn t: its answer, its message in the context, its session and its size.
func (s *state) reply(t *turn, d repliedData) error {
	t.answer = d.Message.Text()
	s.context = append(s.context, entry{turn: t.seq, message: d.Message})
	s.session = d.Session
	s.size = d.Usage.InputTokens + d.Usage.OutputTokens
	return nil
}

// requested records the approval.requested of the turn t.
func (s *state) requested(t *turn, d approvalRequestedData) error {
	ap := &openApproval{approvalRequestedData: d}
	s.approvals = append(s.approvals, ap)
	t.owed = append(t.owed, ap)
	return nil
}

// cardShown records the approval.shown of the turn t.
func (s *state) cardShown(t *turn, d approvalShownData) error {
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	ap.messageID = d.MessageID
	t.owed = slices.DeleteFunc(t.owed, func(owed *openApproval) bool { return owed == ap })
	s.closeIfComplete(t)
	return nil
}

// decided records the approval.decided of the turn t: an approval left unanswered by the message of t, the decision
// of the press of t, or a card of t that could not be shown, which the model is told of.
func (s *state) decided(t *turn, d approvalDecidedData) error {
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	s.approvals = slices.DeleteFunc(s.approvals, func(cur *openApproval) bool { return cur == ap })
	switch d.Status {
	case unanswered:
		t.unanswered = append(t.unanswered, ap)
	case unshown:
		s.tell(t, fmt.Sprintf("[unshown approval for %s (%s): the confirmation prompt could not be shown to the owner: %s; the action did not run]",
			ap.Tool, string(ap.Arguments), d.Error))
		t.owed = slices.DeleteFunc(t.owed, func(owed *openApproval) bool { return owed == ap })
		s.closeIfComplete(t)
	case approved, rejected:
		t.decided, t.status = ap, d.Status
	default:
		return fmt.Errorf("unknown approval status %q", d.Status)
	}
	return nil
}

// called records the tool.started of the turn t.
func (*state) called(t *turn, _ toolStartedData) error {
	t.called = true
	return nil
}

// executed records the tool.executed of the turn t.
func (s *state) executed(t *turn, d toolExecutedData) error {
	t.executed = &d
	return nil
}
