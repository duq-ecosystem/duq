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
	s := &state{session: "kept"}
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
	input, err := json.Marshal(inputData{Channel: "telegram", Address: "1", Message: dialog.Message{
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
	s := &state{}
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
