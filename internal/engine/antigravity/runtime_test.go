package antigravity

import (
	"reflect"
	"testing"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

func TestTheRuntimesChunksBecomeReports(t *testing.T) {
	var got []dialog.Message
	rt := &runtime{call: &call{session: "s", watch: func(m dialog.Message) { got = append(got, m) }}}
	for _, u := range []acp.SessionUpdate{
		acp.UpdateAgentThoughtText("Plan"),
		acp.UpdateAgentMessageText("Hel"),
		acp.UpdateAgentMessageText("lo"),
	} {
		if err := rt.SessionUpdate(t.Context(), acp.SessionNotification{SessionId: "s", Update: u}); err != nil {
			t.Fatal(err)
		}
	}
	plan := dialog.Part{Type: dialog.Reasoning, Content: "Plan"}
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{plan}},
		{Role: dialog.Assistant, Parts: []dialog.Part{plan, {Type: dialog.Text, Content: "Hel"}}},
		{Role: dialog.Assistant, Parts: []dialog.Part{plan, {Type: dialog.Text, Content: "Hello"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the chunks were reported as %v, want %v", got, want)
	}
}
