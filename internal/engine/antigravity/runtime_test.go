package antigravity

import (
	"encoding/json"
	"errors"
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

// TestTheRuntimesFailureReportFailsTheCall feeds the adapter what the runtime sends when its model request fails: the
// session/update and the session/prompt result of such a prompt, as the runtime wrote them but for the request's address.
func TestTheRuntimesFailureReportFailsTheCall(t *testing.T) {
	const update = `{"sessionId":"s","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"\n⚠ agent executor error: generating and executing: request failed: Post \"https://example.com/stream\": Bad Gateway\n"},"messageId":"step-3"}}`
	const result = `{"stopReason":"end_turn"}`
	var n acp.SessionNotification
	var resp acp.PromptResponse
	if err := errors.Join(json.Unmarshal([]byte(update), &n), json.Unmarshal([]byte(result), &resp)); err != nil {
		t.Fatal(err)
	}
	rt := &runtime{call: &call{session: "s"}}
	if err := rt.SessionUpdate(t.Context(), n); err != nil {
		t.Fatal(err)
	}
	_, err := rt.call.reply(resp)
	want := `the Antigravity CLI failed: ⚠ agent executor error: generating and executing: request failed: Post "https://example.com/stream": Bad Gateway`
	if err == nil || err.Error() != want {
		t.Fatalf("the call failed with %v, want %q", err, want)
	}
}

// reported returns the usage of a call whose runtime reported the usage data.
func reported(t *testing.T, data string) dialog.Usage {
	t.Helper()
	var u acp.Usage
	if err := json.Unmarshal([]byte(data), &u); err != nil {
		t.Fatal(err)
	}
	return usage(&u)
}

func TestTheAntigravityRuntimesCacheReadsBecomeTheCacheCount(t *testing.T) {
	got := reported(t, `{"inputTokens":1200,"outputTokens":50,"cachedReadTokens":1000}`)
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

func TestAnAntigravityUsageWithoutCacheReadsReportsNone(t *testing.T) {
	got := reported(t, `{"inputTokens":7,"outputTokens":3}`)
	if want := (dialog.Usage{InputTokens: 7, OutputTokens: 3}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}
