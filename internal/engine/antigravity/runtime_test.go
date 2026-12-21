package antigravity

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

func TestTheRuntimesChunksBecomeReports(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	_, err := rt.call.answer(resp)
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
	t.Parallel()
	got := reported(t, `{"inputTokens":1200,"outputTokens":50,"cachedReadTokens":1000}`)
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

func TestAnAntigravityUsageWithoutCacheReadsReportsNone(t *testing.T) {
	t.Parallel()
	got := reported(t, `{"inputTokens":7,"outputTokens":3}`)
	if want := (dialog.Usage{InputTokens: 7, OutputTokens: 3}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

func TestTheAgentFileNamesDuqsServerOnlyWhenItHasAnAddress(t *testing.T) {
	t.Parallel()
	without, err := agentFile("System text.", "", "")
	if err != nil {
		t.Fatal(err)
	}
	with, err := agentFile("System text.", "http://127.0.0.1:5000/mcp", `Bearer "quoted"`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(without, "mcpServers: []") || strings.Contains(without, "url:") ||
		!strings.Contains(with, `url: "http://127.0.0.1:5000/mcp"`) || !strings.Contains(with, `Authorization: "Bearer \"quoted\""`) {
		t.Fatalf("the agent file is\n%s\nwithout an address and\n%s\nwith one", without, with)
	}
}

func TestRequestPermissionAllowsOnlyOfferedDuqMCPTools(t *testing.T) {
	t.Parallel()
	options := []acp.PermissionOption{
		{OptionId: "allow", Kind: acp.PermissionOptionKindAllowOnce},
		{OptionId: "deny", Kind: acp.PermissionOptionKindRejectOnce},
	}
	cases := []struct {
		name         string
		offered      map[string]bool
		toolName     string
		rawInput     string
		wantOption   acp.PermissionOptionId
		wantRejected bool
	}{
		{
			name:       "call_mcp_tool duq offered",
			offered:    map[string]bool{"read_note": true},
			toolName:   "call_mcp_tool",
			rawInput:   `{"ServerName":"duq","ToolName":"read_note"}`,
			wantOption: "allow",
		},
		{
			name:       "mcp__duq__ prefix offered",
			offered:    map[string]bool{"read_note": true},
			toolName:   "mcp__duq__read_note",
			wantOption: "allow",
		},
		{
			name:       "mcp_duq_ prefix offered",
			offered:    map[string]bool{"read_note": true},
			toolName:   "mcp_duq_read_note",
			wantOption: "allow",
		},
		{
			name:       "duq/ prefix offered",
			offered:    map[string]bool{"read_note": true},
			toolName:   "duq/read_note",
			wantOption: "allow",
		},
		{
			name:         "call_mcp_tool other server rejected",
			offered:      map[string]bool{"read_note": true},
			toolName:     "call_mcp_tool",
			rawInput:     `{"ServerName":"other","ToolName":"read_note"}`,
			wantOption:   "deny",
			wantRejected: true,
		},
		{
			name:         "call_mcp_tool unoffered tool rejected",
			offered:      map[string]bool{"read_note": true},
			toolName:     "call_mcp_tool",
			rawInput:     `{"ServerName":"duq","ToolName":"delete_note"}`,
			wantOption:   "deny",
			wantRejected: true,
		},
		{
			name:         "builtin tool rejected when tools offered",
			offered:      map[string]bool{"read_note": true},
			toolName:     "read_file",
			wantOption:   "deny",
			wantRejected: true,
		},
		{
			name:         "duq tool rejected when no tools active",
			offered:      nil,
			toolName:     "call_mcp_tool",
			rawInput:     `{"ServerName":"duq","ToolName":"read_note"}`,
			wantOption:   "deny",
			wantRejected: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rt := &runtime{mcp: mcpConfig{tools: tc.offered}, call: &call{session: "s"}}
			update := acp.ToolCallUpdate{Name: acp.PatchSet(tc.toolName)}
			if tc.rawInput != "" {
				update.RawInput = acp.PatchSet(json.RawMessage(tc.rawInput))
			}
			resp, err := rt.RequestPermission(t.Context(), acp.RequestPermissionRequest{
				SessionId: "s",
				ToolCall:  update,
				Options:   options,
			})
			if err != nil {
				t.Fatalf("RequestPermission: %v", err)
			}
			if resp.Outcome.Selected == nil || resp.Outcome.Selected.OptionId != tc.wantOption {
				t.Fatalf("selected = %+v, want %q", resp.Outcome.Selected, tc.wantOption)
			}
			if rt.call.rejected != tc.wantRejected {
				t.Fatalf("rejected = %v, want %v", rt.call.rejected, tc.wantRejected)
			}
		})
	}
}

func TestTheAntigravityAdapterAsksTheRuntimeForDuqsToolsWhole(t *testing.T) {
	t.Parallel()
	with, err := sessionMeta("http://127.0.0.1:5000/mcp")
	if err != nil {
		t.Fatal(err)
	}
	without, err := sessionMeta("")
	if err != nil {
		t.Fatal(err)
	}
	want := acp.Meta{"antigravity": json.RawMessage(`{"eagerMcpServers":["duq"]}`)}
	if !reflect.DeepEqual(with, want) || len(without) != 0 {
		t.Fatalf("the _meta is %v with tools and %v without, want %v and none", with, without, want)
	}
}
