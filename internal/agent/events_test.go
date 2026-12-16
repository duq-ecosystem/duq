package agent

import (
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
)

func TestContextHoldsWhatTheOwnerWasToldAboutAFailedTurn(t *testing.T) {
	input, err := json.Marshal(inputData{Channel: "telegram", Address: "1", Message: dialog.Message{
		Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "first"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	failed, err := json.Marshal(finishedData{Error: "the model did not answer in time."})
	if err != nil {
		t.Fatal(err)
	}
	s := &state{greeted: map[string]bool{}, session: "kept"}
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
