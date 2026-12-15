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
	Message dialog.Message `json:"message"`
}

// repliedData is the data of a model.replied.
type repliedData struct {
	Message dialog.Message `json:"message"`
	Usage   dialog.Usage   `json:"usage"`
	Session string         `json:"session"`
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
	// context holds the user message of every started turn and the model message of every model.replied.
	context []dialog.Message
	// session is the engine session of the latest model.replied.
	session string
	// greeted holds the names of the channels with an owner.greeted.
	greeted map[string]bool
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
		s.context = append(s.context, t.input.Message)
	case modelReplied:
		var d repliedData
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return err
		}
		t.answer = d.Message.Text()
		s.context = append(s.context, d.Message)
		s.session = d.Session
	case turnFinished:
		var d finishedData
		if err := json.Unmarshal(e.Data, &d); err != nil {
			return err
		}
		t.failure, t.finished = d.Error, true
	case answerDelivered:
		s.open = slices.DeleteFunc(s.open, func(o *turn) bool { return o == t })
	default:
		return fmt.Errorf("unknown event type %q", e.Type)
	}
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
