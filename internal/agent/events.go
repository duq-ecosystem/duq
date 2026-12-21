package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// The types of the events of a turn, in the order a delivered answer leaves them.
const (
	inputReceived   = "input.received"
	turnStarted     = "turn.started"
	modelReplied    = "model.replied"
	turnFinished    = "turn.finished"
	answerDelivered = "answer.delivered"
)

// answerWithheld is the type of the event that closes a turn whose answer is the silence marker: nothing was sent.
const answerWithheld = "answer.withheld"

// contextCompacted is the type of the event that records a summary of the conversation, made before the model call
// of the turn it names.
const contextCompacted = "context.compacted"

// ownerGreeted is the type of the event that recorded the fixed greeting of the owner through a channel, which earlier
// versions sent; journals written by them hold it, and it changes nothing.
const ownerGreeted = "owner.greeted"

// The types of the events of an approval lifecycle, kept in the append-only journal (A-6).
const (
	approvalRequested = "approval.requested"
	approvalShown     = "approval.shown"
	approvalDecided   = "approval.decided"
	toolExecuted      = "tool.executed"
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

// unknownKindError is the error of an input.received of a kind the table of kinds does not hold, an empty one
// included.
type unknownKindError kind

func (k unknownKindError) Error() string { return fmt.Sprintf("unknown input kind %q", string(k)) }

// inputKind is everything the fold does differently for the kinds of input.
type inputKind struct {
	// received takes what the input.received e tells the state beyond the turn it opens.
	received func(s *state, e journal.Event)
	// text returns the answer of the finished turn before the silence marker is applied.
	text func(t *turn) string
	// start records the turn.started of the turn.
	start func(s *state, t *turn)
	// seen returns the message of the turn as the model sees it.
	seen func(t *turn) dialog.Message
}

// kinds is the table of the kinds of input.
var kinds = map[kind]inputKind{ //nolint:gochecknoglobals // the table of the fold: a map cannot be a constant.
	kindMessage:  {received: (*state).nothingBeyond, text: (*turn).modelAnswer, start: (*state).see, seen: (*turn).messageSeen},
	kindVersion:  {received: (*state).greeted, text: (*turn).modelAnswer, start: (*state).see, seen: (*turn).messageSeen},
	kindApproval: {received: (*state).nothingBeyond, text: (*turn).approvalAnswer, start: (*state).seeDecision, seen: (*turn).approvalNotice},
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

// approvalRequestedData is the data of an approval.requested event.
type approvalRequestedData struct {
	ID          string          `json:"id"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	Arguments   json.RawMessage `json:"arguments"`
	Channel     string          `json:"channel"`
	Address     string          `json:"address"`
}

// requestedData returns the data of the approval.requested of the pending call p shown at the address of the channel.
func requestedData(p approval.Pending, channel, address string) approvalRequestedData {
	return approvalRequestedData{
		ID: p.ID, Tool: p.Tool, Description: p.Description, Arguments: p.Arguments, Channel: channel, Address: address,
	}
}

// pending returns the pending call the approval.requested d records.
func (d approvalRequestedData) pending() approval.Pending {
	return approval.Pending{ID: d.ID, Tool: d.Tool, Description: d.Description, Arguments: d.Arguments}
}

// approvalShownData is the data of an approval.shown event.
type approvalShownData struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
}

// approvalDecidedData is the data of an approval.decided event.
type approvalDecidedData struct {
	ID string `json:"id"`
	// Status is the channel.ApprovalStatus of the decision.
	Status string `json:"status"`
}

// toolExecutedData is the data of a tool.executed event.
type toolExecutedData struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Content string `json:"content"`
	IsError bool   `json:"is_error"`
}

// event returns an event of the turn with the data.
func event(turn int64, eventType string, data any) (journal.Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return journal.Event{}, err
	}
	return journal.Event{Turn: turn, Type: eventType, Data: raw}, nil
}

// decode returns the data of the event e.
func decode[T any](e journal.Event) (T, error) {
	var d T
	err := json.Unmarshal(e.Data, &d)
	return d, err
}

// turn is what the journal says about one turn whose answer is not delivered or withheld yet.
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
	failure    string
	finished   bool
	answered   bool
	requested  []*openApproval
	decided    *decidedApproval
	executed   *toolExecutedData
	unanswered []openApproval
}

// openApproval holds a pending approval folded from approval.requested until it is decided.
type openApproval struct {
	approvalRequestedData
	turn      int64
	messageID string
	shown     bool
	decided   bool
}

// decidedApproval records the approval decided on a kindApproval turn.
type decidedApproval struct {
	approval.Pending
	status channel.ApprovalStatus
}

// text is what the owner is sent once the turn has finished, and whether anything is sent.
func (t *turn) text() (string, bool) {
	if t.failure != "" {
		return "Turn failed: " + t.failure, true
	}
	return shown(t.kind.text(t))
}

// modelAnswer returns the model's answer of the turn.
func (t *turn) modelAnswer() string { return t.answer }

// approvalAnswer returns the answer of a finished turn of an approval: the silence marker when the approval was no
// longer pending and the turn ended without a step, else the model's.
func (t *turn) approvalAnswer() string {
	if t.decided == nil {
		return silence
	}
	return t.answer
}

// unshown returns the requested approvals of t that have neither been shown nor decided.
func (t *turn) unshown() []*openApproval {
	var out []*openApproval
	for _, ap := range t.requested {
		if !ap.shown && !ap.decided {
			out = append(out, ap)
		}
	}
	return out
}

// state is the view of the journal the runner works from.
type state struct {
	// last is the seq of the last event read.
	last int64
	// open holds the turns without answer.delivered or answer.withheld, in seq order.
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
		err := s.apply(e)
		var unknown unknownKindError
		if errors.As(err, &unknown) {
			return fmt.Errorf("event %d: %w", e.Seq, err)
		}
		if err != nil {
			return fmt.Errorf("event %d (%s): %w", e.Seq, e.Type, err)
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
	return handle(s, t, e)
}

// turnEvents are the handlers of the events of an open turn by their type.
var turnEvents = map[string]func(*state, *turn, journal.Event) error{ //nolint:gochecknoglobals // the table of the fold: a map cannot be a constant.
	turnStarted:       (*state).start,
	contextCompacted:  func(s *state, _ *turn, e journal.Event) error { return s.compact(e) },
	modelReplied:      (*state).reply,
	turnFinished:      (*state).finish,
	answerDelivered:   (*state).answered,
	answerWithheld:    (*state).answered,
	approvalRequested: (*state).requested,
	approvalShown:     (*state).cardShown,
	approvalDecided:   (*state).decided,
	toolExecuted:      (*state).executed,
}

// received opens the turn of the input.received e with the entry of its kind, and has the kind take the rest.
func (s *state) received(e journal.Event) error {
	t := &turn{seq: e.Seq, origin: e.Origin}
	if err := json.Unmarshal(e.Data, &t.input); err != nil {
		return err
	}
	k, ok := kinds[t.input.Kind]
	if !ok {
		return unknownKindError(t.input.Kind)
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
func (s *state) start(t *turn, _ journal.Event) error {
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

// answered records the answer.delivered or answer.withheld of the turn t.
func (s *state) answered(t *turn, _ journal.Event) error {
	t.answered = true
	s.closeIfComplete(t)
	return nil
}

// closeIfComplete closes the turn t once its answer is delivered or withheld and every approval it requested is
// shown or decided.
func (s *state) closeIfComplete(t *turn) {
	if !t.answered || len(t.unshown()) > 0 {
		return
	}
	s.open = slices.DeleteFunc(s.open, func(o *turn) bool { return o == t })
}

// finish records the turn.finished of the turn t. A started turn that failed puts what the owner is told into the
// context as a message of the assistant, so that the model does not answer its message in a later turn; and a failed
// turn ends the engine session, which may hold that message unanswered, so that the next call builds one from the
// context.
func (s *state) finish(t *turn, e journal.Event) error {
	d, err := decode[finishedData](e)
	if err != nil {
		return err
	}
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
func (s *state) compact(e journal.Event) error {
	d, err := decode[compactedData](e)
	if err != nil {
		return err
	}
	s.summary, s.session, s.size = d.Summary, "", 0
	s.context = slices.DeleteFunc(s.context, func(c entry) bool { return c.turn <= d.Through })
	return nil
}

// reply records the model.replied of the turn t: its answer, its message in the context, its session and its size.
func (s *state) reply(t *turn, e journal.Event) error {
	d, err := decode[repliedData](e)
	if err != nil {
		return err
	}
	t.answer = d.Message.Text()
	s.context = append(s.context, entry{turn: t.seq, message: d.Message})
	s.session = d.Session
	s.size = d.Usage.InputTokens + d.Usage.OutputTokens
	return nil
}

// requested records the approval.requested of the turn t.
func (s *state) requested(t *turn, e journal.Event) error {
	d, err := decode[approvalRequestedData](e)
	if err != nil {
		return err
	}
	ap := &openApproval{approvalRequestedData: d, turn: t.seq}
	s.approvals = append(s.approvals, ap)
	t.requested = append(t.requested, ap)
	return nil
}

// cardShown records the approval.shown of the turn t.
func (s *state) cardShown(t *turn, e journal.Event) error {
	d, err := decode[approvalShownData](e)
	if err != nil {
		return err
	}
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	ap.shown, ap.messageID = true, d.MessageID
	s.closeIfComplete(t)
	return nil
}

// decided records the approval.decided of the turn t: an approval left unanswered by the message of t, or the
// decision of the press of t.
func (s *state) decided(t *turn, e journal.Event) error {
	d, err := decode[approvalDecidedData](e)
	if err != nil {
		return err
	}
	status := channel.ApprovalStatus(d.Status)
	if status != channel.ApprovalApproved && status != channel.ApprovalRejected && status != channel.ApprovalUnanswered {
		return fmt.Errorf("unknown approval status %q", d.Status)
	}
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	ap.decided = true
	s.approvals = slices.DeleteFunc(s.approvals, func(cur *openApproval) bool { return cur == ap })
	if asking := s.turn(ap.turn); asking != nil {
		s.closeIfComplete(asking)
	}
	if status == channel.ApprovalUnanswered {
		t.unanswered = append(t.unanswered, *ap)
		return nil
	}
	t.decided = &decidedApproval{Pending: ap.pending(), status: status}
	return nil
}

// executed records the tool.executed of the turn t.
func (s *state) executed(t *turn, e journal.Event) error {
	d, err := decode[toolExecutedData](e)
	if err != nil {
		return err
	}
	t.executed = &d
	return nil
}
