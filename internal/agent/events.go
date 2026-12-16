package agent

import (
	"encoding/json"
	"fmt"
	"slices"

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

// contextCompacted is the type of the event that records a summary of the conversation, made before the model call
// of the turn it names.
const contextCompacted = "context.compacted"

// ownerGreeted is the type of the event that records the greeting of the owner through a channel; it has no turn.
const ownerGreeted = "owner.greeted"

// greetedData is the data of an owner.greeted.
type greetedData struct {
	Channel string `json:"channel"`
}

// inputData is the data of an input.received.
type inputData struct {
	Channel string         `json:"channel"`
	Address string         `json:"address"`
	User    string         `json:"user"`
	Message dialog.Message `json:"message"`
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

// event returns an event of the turn with the data.
func event(turn int64, eventType string, data any) (journal.Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return journal.Event{}, err
	}
	return journal.Event{Turn: turn, Type: eventType, Data: raw}, nil
}

// turn is what the journal says about one turn whose answer is not delivered yet.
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
}

// text is what the owner is sent once the turn has finished.
func (t *turn) text() string {
	if t.failure != "" {
		return "Turn failed: " + t.failure
	}
	return t.answer
}

// state is the view of the journal the runner works from.
type state struct {
	// last is the seq of the last event read.
	last int64
	// open holds the turns without answer.delivered, in seq order.
	open []*turn
	// context holds the user message of every started turn, the model message of every model.replied and, for a
	// failed turn, what the owner was told as a message of the assistant, of the turns the summary does not reach.
	context []entry
	// summary is the summary of the latest context.compacted.
	summary string
	// session is the engine session of the latest model.replied after the latest context.compacted and the latest
	// failed turn.
	session string
	// size is the size of the context: the token counts of the latest model.replied after the latest
	// context.compacted.
	size int64
	// greeted holds the names of the channels with an owner.greeted.
	greeted map[string]bool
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
// when that leaves none.
func (s *state) cut(current int64, keep int) int64 {
	var turns []int64
	for _, e := range s.context {
		if e.turn < current && (len(turns) == 0 || turns[len(turns)-1] != e.turn) {
			turns = append(turns, e.turn)
		}
	}
	if len(turns) > keep {
		return turns[len(turns)-keep-1]
	}
	return turns[len(turns)-1]
}

// fold applies the events, read in order, to the state.
func (s *state) fold(events []journal.Event) error {
	for _, e := range events {
		if err := s.apply(e); err != nil {
			return fmt.Errorf("event %d (%s): %w", e.Seq, e.Type, err)
		}
		s.last = e.Seq
	}
	return nil
}

func (s *state) apply(e journal.Event) error {
	switch e.Type {
	case inputReceived:
		t := &turn{seq: e.Seq, origin: e.Origin}
		s.open = append(s.open, t)
		return json.Unmarshal(e.Data, &t.input)
	case ownerGreeted:
		return s.greet(e)
	}
	t := s.turn(e.Turn)
	if t == nil {
		return fmt.Errorf("turn %d is not open", e.Turn)
	}
	switch e.Type {
	case turnStarted:
		t.started = true
		s.context = append(s.context, entry{turn: t.seq, message: t.input.Message})
	case contextCompacted:
		return s.compact(e)
	case modelReplied:
		return s.reply(t, e)
	case turnFinished:
		return s.finish(t, e)
	case answerDelivered:
		s.open = slices.DeleteFunc(s.open, func(o *turn) bool { return o == t })
	default:
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	return nil
}

// finish records the turn.finished of the turn t. A started turn that failed puts what the owner is told into the
// context as a message of the assistant, so that the model does not answer its message in a later turn; and a failed
// turn ends the engine session, which may hold that message unanswered, so that the next call builds one from the
// context.
func (s *state) finish(t *turn, e journal.Event) error {
	var d finishedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	t.failure, t.finished = d.Error, true
	if t.failure == "" {
		return nil
	}
	s.session = ""
	if t.started {
		s.context = append(s.context, entry{turn: t.seq, message: dialog.Message{
			Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: t.text()}},
		}})
	}
	return nil
}

// compact replaces the turns a context.compacted summarises by its summary, and starts a new engine session and size.
func (s *state) compact(e journal.Event) error {
	var d compactedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	s.summary, s.session, s.size = d.Summary, "", 0
	s.context = slices.DeleteFunc(s.context, func(c entry) bool { return c.turn <= d.Through })
	return nil
}

// reply records the model.replied of the turn t: its answer, its message in the context, its session and its size.
func (s *state) reply(t *turn, e journal.Event) error {
	var d repliedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	t.answer = d.Message.Text()
	s.context = append(s.context, entry{turn: t.seq, message: d.Message})
	s.session = d.Session
	s.size = d.Usage.InputTokens + d.Usage.OutputTokens
	return nil
}

// greet records the channel of an owner.greeted.
func (s *state) greet(e journal.Event) error {
	var d greetedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	if s.greeted == nil {
		s.greeted = map[string]bool{}
	}
	s.greeted[d.Channel] = true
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
