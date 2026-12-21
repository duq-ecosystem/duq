package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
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

// inputKind is everything that differs between the kinds of input; a nil function leaves a turn of the kind as a turn
// of a message is there.
type inputKind struct {
	// received takes what the input.received e tells the state beyond the turn it opens.
	received func(s *state, e journal.Event)
	// text returns the answer of the finished turn in place of the model's.
	text func(t *turn) string
	// start records the turn.started of the turn in place of putting its message into the context.
	start func(s *state, t *turn)
	// seen returns the message of the turn as the model sees it.
	seen func(t *turn) dialog.Message
	// before runs before the step of the turn and reports whether the step goes on.
	before func(ctx context.Context, t *turn) (bool, error)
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

// approvalDecidedData is the data of an approval.decided event.
type approvalDecidedData struct {
	ID string `json:"id"`
	// Status is the channel.ApprovalStatus of the decision.
	Status string `json:"status"`
}

// event returns an event of the turn with the data.
func event(turn int64, eventType string, data any) (journal.Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return journal.Event{}, err
	}
	return journal.Event{Turn: turn, Type: eventType, Data: raw}, nil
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
	failure      string
	finished     bool
	answered     bool
	contextAdded bool
	requested    []*openApproval
	decided      *decidedApproval
	executed     *toolExecutedData
	unanswered   []openApproval
}

// text is what the owner is sent once the turn has finished, and whether anything is sent.
func (t *turn) text() (string, bool) {
	if t.failure != "" {
		return "Turn failed: " + t.failure, true
	}
	if t.kind.text != nil {
		return shown(t.kind.text(t))
	}
	return shown(t.answer)
}

// state is the view of the journal the runner works from.
type state struct {
	// kinds is the table of the kinds of input.
	kinds map[kind]inputKind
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

// entry is a message of the context with the seq of the input.received of its turn.
type entry struct {
	turn    int64
	message dialog.Message
}

// messages returns the messages of the context of the turns up to the one whose input.received has the seq through.
func (s *state) messages(through int64) []dialog.Message {
	var out []dialog.Message
	for _, e := range s.context {
		if e.turn <= through {
			out = append(out, e.message)
		}
	}
	return out
}

// cut returns the seq of the latest turn a compaction before the model call of the turn current summarises: of the
// turns of the context that started before current, the latest before the keep latest of them, or the latest of them
// when that leaves none. A context without a turn before current has nothing to summarise, and cut fails.
func (s *state) cut(current int64, keep int) (int64, error) {
	var turns []int64
	for _, e := range s.context {
		if e.turn < current && (len(turns) == 0 || turns[len(turns)-1] != e.turn) {
			turns = append(turns, e.turn)
		}
	}
	switch {
	case len(turns) == 0:
		return 0, fmt.Errorf("the context holds no turn before turn %d to summarise", current)
	case len(turns) > keep:
		return turns[len(turns)-keep-1], nil
	}
	return turns[len(turns)-1], nil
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

// received opens the turn of the input.received e with the entry of its kind, and has the kind take the rest.
func (s *state) received(e journal.Event) error {
	t := &turn{seq: e.Seq, origin: e.Origin}
	s.open = append(s.open, t)
	if err := json.Unmarshal(e.Data, &t.input); err != nil {
		return err
	}
	k, ok := s.kinds[t.input.Kind]
	if !ok {
		return unknownKindError(t.input.Kind)
	}
	t.kind = k
	if k.received != nil {
		k.received(s, e)
	}
	return nil
}

// greeted takes the last greeted version from the input.received e of a version.
func (s *state) greeted(e journal.Event) {
	s.lastVersion = strings.TrimPrefix(e.Origin, versionOrigin)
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
	return s.applyToTurn(t, e)
}

// turnEvents are the handlers of the events of an open turn by their type.
var turnEvents = map[string]func(*state, *turn, journal.Event) error{ //nolint:gochecknoglobals // the table of the fold: a map cannot be a constant.
	turnStarted:       (*state).start,
	contextCompacted:  func(s *state, _ *turn, e journal.Event) error { return s.compact(e) },
	modelReplied:      (*state).reply,
	turnFinished:      (*state).finish,
	answerDelivered:   (*state).answered,
	answerWithheld:    (*state).answered,
	approvalRequested: (*state).foldApprovalRequested,
	approvalShown:     (*state).foldApprovalShown,
	approvalDecided:   (*state).foldApprovalDecided,
	toolExecuted:      (*state).foldToolExecuted,
}

// applyToTurn applies the event e of the open turn t by the handler of its type.
func (s *state) applyToTurn(t *turn, e journal.Event) error {
	handle, ok := turnEvents[e.Type]
	if !ok {
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	return handle(s, t, e)
}

// start records the turn.started of the turn t: the message of its input in the context, unless its kind starts it.
func (s *state) start(t *turn, _ journal.Event) error {
	t.started = true
	if t.kind.start != nil {
		t.kind.start(s, t)
		return nil
	}
	s.context = append(s.context, entry{turn: t.seq, message: t.seen()})
	return nil
}

// answered records the answer.delivered or answer.withheld of the turn t.
func (s *state) answered(t *turn, _ journal.Event) error {
	t.answered = true
	s.closeIfComplete(t)
	return nil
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

// decode returns the data of the event e.
func decode[T any](e journal.Event) (T, error) {
	var d T
	err := json.Unmarshal(e.Data, &d)
	return d, err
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

// turn returns the open turn whose input.received has the seq.
func (s *state) turn(seq int64) *turn {
	for _, t := range s.open {
		if t.seq == seq {
			return t
		}
	}
	return nil
}
