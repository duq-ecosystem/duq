package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/said"
)

// The types of the events, kept in the append-only journal (A-6).
const (
	// The events of a turn, in the order a delivered answer leaves them.
	inputReceived event[inputData]    = "input.received"
	turnStarted   event[noData]       = "turn.started"
	modelReplied  event[repliedData]  = "model.replied"
	turnFinished  event[finishedData] = "turn.finished"
	// answerPart follows each sent message of an answer that has a later one: their count is the message to continue
	// from.
	answerPart event[noData] = "answer.part"
	// sendFailed closes a turn at the message of its outcome whose send failed, with the cause.
	sendFailed event[sendFailedData] = "send.failed"
	// answerUndelivered is the send.failed of a message refused for good as earlier versions recorded it, with its
	// error alone; journals written by them hold it.
	answerUndelivered event[sendFailedData] = "answer.undelivered"
	answerDelivered   event[noData]         = "answer.delivered"
	// answerWithheld closes a turn whose answer sends nothing: nothing was sent.
	answerWithheld event[noData] = "answer.withheld"
	// contextCompacted records a summary of the conversation, made before the model call of the turn it names.
	contextCompacted event[compactedData] = "context.compacted"
	// ownerGreeted recorded the fixed greeting of the owner through a channel, which earlier versions sent; journals
	// written by them hold it, and it changes nothing.
	ownerGreeted = "owner.greeted"
	// The events of an approval lifecycle.
	approvalRequested event[approvalRequestedData] = "approval.requested"
	approvalShown     event[approvalShownData]     = "approval.shown"
	approvalDecided   event[approvalDecidedData]   = "approval.decided"
	// toolStarted precedes the run of an approved call: without its tool.executed after it, the call was cut off.
	toolStarted  event[toolStartedData]  = "tool.started"
	toolExecuted event[toolExecutedData] = "tool.executed"
	// The events of a command of the core, which belong to no turn: commandReceived has the origin of the message
	// or the press that called the command, and commandEnded follows the command's return.
	commandReceived event[commandData] = "command.received"
	commandEnded    event[endedData]   = "command.ended"
)

// The beginnings of the origins of the core's own inputs: of a version, followed by the version, and of a notice,
// followed by a random text.
const (
	versionOrigin = "version:"
	noticeOrigin  = "notice:"
)

// kind is what an input is.
type kind string

// The kinds of input: a person's message through a channel, the core's own notice that it came up on a version, the
// owner's press on an approval card, and the core's notice of what happened outside a turn.
const (
	kindMessage  kind = "message"
	kindVersion  kind = "version"
	kindApproval kind = "approval"
	kindNotice   kind = "notice"
)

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

// sendFailedData is the data of a send.failed: the error of the send, and whether the platform refused the message
// for good; a message not refused did not arrive.
type sendFailedData struct {
	Error   string `json:"error"`
	Refused bool   `json:"refused,omitempty"`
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

// commandData is the data of a command.received: where the reply of the command goes and the command's name, and no
// word of its call.
type commandData struct {
	Channel string `json:"channel"`
	Address string `json:"address"`
	Command string `json:"command"`
}

// endedData is the data of a command.ended: the origin of its command.received.
type endedData struct {
	ID string `json:"id"`
}

// event is a type of event whose data is a T: an event is written and folded with the data of its type only.
type event[T any] string

// record is an event of a turn before it is marshalled: its type and its data.
type record struct {
	eventType string
	data      func() ([]byte, error)
}

// of returns the record of an event of the type e with its data.
func (e event[T]) of(data T) record {
	return record{string(e), func() ([]byte, error) { return json.Marshal(data) }}
}

// handler is the handler of the events of one type of an open turn.
type handler struct {
	eventType string
	handle    func(*state, *turn, journal.Event) error
}

// on returns the handler of the events of the type e of an open turn: it decodes the data and has handle take it.
func on[T any](e event[T], handle func(*state, *turn, T) error) handler {
	return handler{string(e), func(s *state, t *turn, ev journal.Event) error {
		var d T
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return err
		}
		return handle(s, t, d)
	}}
}

// turn is what the journal says about one open turn: one whose answer is not delivered or withheld yet, or one of
// whose requested approvals is not shown yet.
type turn struct {
	seq     int64
	origin  string
	input   inputData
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

// text is what the owner is sent once the turn has finished, and whether anything is sent: nothing of a press on an
// approval no longer pending, whose turn ended without a step.
func (t *turn) text() (string, bool) {
	if t.failure != "" {
		return "Turn failed: " + t.failure, true
	}
	if t.input.Kind == kindApproval && t.decided == nil {
		return "", false
	}
	return visible(t.answer, false)
}

// call is what the journal says about one command of the core that has no end.
type call struct {
	seq    int64
	origin string
	commandData
}

// state is the view of the journal the runner works from.
type state struct {
	// commands holds the commands of the core without a command.ended, in seq order.
	commands []*call
	// last is the seq of the last event read.
	last int64
	// open holds the turns without answer.delivered or answer.withheld, or with a requested approval not shown, in
	// seq order.
	open []*turn
	// context holds the user message of every started turn as the model sees it, the model message of every
	// model.replied and, for a failed turn, the core's note of the failure as a user message, of the turns the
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

// command returns the first command without an end, unless an open turn stands before it in the journal; nil then
// and for none.
func (s *state) command() *call {
	if len(s.commands) == 0 || len(s.open) > 0 && s.open[0].seq < s.commands[0].seq {
		return nil
	}
	return s.commands[0]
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
	case string(inputReceived):
		return s.received(e)
	case string(commandReceived):
		c := &call{seq: e.Seq, origin: e.Origin}
		s.commands = append(s.commands, c)
		return json.Unmarshal(e.Data, &c.commandData)
	case string(commandEnded):
		var d endedData
		err := json.Unmarshal(e.Data, &d)
		s.commands = slices.DeleteFunc(s.commands, func(c *call) bool { return c.origin == d.ID })
		return err
	case ownerGreeted:
		return nil
	}
	t := s.turn(e.Turn)
	if t == nil {
		return fmt.Errorf("turn %d is not open", e.Turn)
	}
	i := slices.IndexFunc(turnEvents, func(h handler) bool { return h.eventType == e.Type })
	if i < 0 {
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	if err := turnEvents[i].handle(s, t, e); err != nil {
		return fmt.Errorf("%s: %w", e.Type, err)
	}
	return nil
}

// turnEvents are the handlers of the events of an open turn, one for each type.
var turnEvents = []handler{ //nolint:gochecknoglobals // the table of the fold: a slice cannot be a constant.
	on(turnStarted, (*state).start),
	on(contextCompacted, (*state).compact),
	on(modelReplied, (*state).reply),
	on(turnFinished, (*state).finish),
	on(answerPart, (*state).part),
	on(sendFailed, (*state).failed),
	on(answerUndelivered, (*state).refused),
	on(answerDelivered, (*state).answered),
	on(answerWithheld, (*state).answered),
	on(approvalRequested, (*state).requested),
	on(approvalShown, (*state).cardShown),
	on(approvalDecided, (*state).decided),
	on(toolStarted, (*state).called),
	on(toolExecuted, (*state).executed),
}

// received opens the turn of the input.received e; an input of a version is the last one greeted.
func (s *state) received(e journal.Event) error {
	t := &turn{seq: e.Seq, origin: e.Origin}
	if err := json.Unmarshal(e.Data, &t.input); err != nil {
		return err
	}
	switch t.input.Kind {
	case kindVersion:
		s.lastVersion = strings.TrimPrefix(e.Origin, versionOrigin)
	case kindMessage, kindApproval, kindNotice:
	default:
		return fmt.Errorf("unknown input kind %q", t.input.Kind)
	}
	s.open = append(s.open, t)
	return nil
}

// start records the turn.started of the turn t and puts its message as the model sees it into the context; a press on
// an approval no longer open puts nothing.
func (s *state) start(t *turn, _ noData) error {
	t.started = true
	switch t.input.Kind {
	case kindMessage, kindVersion, kindNotice:
		s.context = append(s.context, entry{turn: t.seq, message: t.messageSeen()})
	case kindApproval:
		if t.decided != nil {
			s.context = append(s.context, entry{turn: t.seq, message: t.approvalNotice()})
		}
	}
	return nil
}

// part records the answer.part of the turn t.
func (*state) part(t *turn, _ noData) error {
	t.parts++
	return nil
}

// failed records the send.failed of the turn t, which closes it as an answer does, and tells the model how many
// messages of what the turn sent, its answer or the text of its failure, arrived, how the send of the next failed and
// why.
func (s *state) failed(t *turn, d sendFailedData) error {
	how := "the next did not arrive and may or may not have been posted: "
	if d.Refused {
		how = "the platform refused the next for good: "
	}
	s.tell(t, said.Text{
		said.Ours(fmt.Sprintf("[send failed: %d of the messages of the answer above, or of the text sent instead of one, reached the owner; %s", t.parts, how)),
		said.Theirs(d.Error), said.Ours("]"),
	})
	return s.answered(t, noData{})
}

// refused records the answer.undelivered of the turn t as the send.failed of a refused message that it is.
func (s *state) refused(t *turn, d sendFailedData) error {
	d.Refused = true
	return s.failed(t, d)
}

// tell puts the notice, framed, into the context as a user message of the turn t. It stands after the turn's assistant
// message, so the next model call gives it to the engine session as it gives every message after the last assistant
// one.
func (s *state) tell(t *turn, notice said.Text) {
	s.context = append(s.context, entry{turn: t.seq, message: dialog.TextMessage(dialog.User, notice.Framed())})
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

// finish records the turn.finished of the turn t. A started turn that failed tells the model, in the core's words and
// not as a message of the assistant, that it produced no answer, why, and what the core sends the owner in its place,
// so that the model neither takes the failure for an answer of its own that was not delivered nor answers the turn's
// message in a later turn; and a failed turn ends the engine session, which may hold that message unanswered, so that
// the next call builds one from the context.
func (s *state) finish(t *turn, d finishedData) error {
	t.failure, t.finished = d.Error, true
	if t.failure == "" {
		return nil
	}
	s.session = ""
	if t.started {
		told, _ := t.text()
		s.tell(t, said.Text{
			said.Ours("[the turn of the message above failed before it produced an answer: "), said.Theirs(t.failure),
			said.Ours(". The core sends the owner "), said.Theirs(told), said.Ours(" instead of an answer; no answer is owed for that message]"),
		})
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
		s.tell(t, said.Text{
			said.Ours(fmt.Sprintf("[unshown approval for %s (%s): the confirmation prompt could not be shown to the owner: ", ap.Tool, string(ap.Arguments))),
			said.Theirs(d.Error), said.Ours("; the action did not run]"),
		})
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
