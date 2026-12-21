package antigravity

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/tools"
)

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

func TestTheRuntimeIsAllowedOnlyTheOfferedToolsOfDuq(t *testing.T) {
	t.Parallel()
	options := []acp.PermissionOption{
		{OptionId: "allow", Kind: acp.PermissionOptionKindAllowOnce},
		{OptionId: "deny", Kind: acp.PermissionOptionKindRejectOnce},
	}
	cases := []struct {
		name         string
		offered      []tools.Tool
		toolName     string
		rawInput     string
		wantOption   acp.PermissionOptionId
		wantRejected bool
	}{
		{
			name:       "call_mcp_tool duq offered",
			offered:    []tools.Tool{{Name: "read_note"}},
			toolName:   "call_mcp_tool",
			rawInput:   `{"ServerName":"duq","ToolName":"read_note"}`,
			wantOption: "allow",
		},

		{
			name:         "call_mcp_tool other server rejected",
			offered:      []tools.Tool{{Name: "read_note"}},
			toolName:     "call_mcp_tool",
			rawInput:     `{"ServerName":"other","ToolName":"read_note"}`,
			wantOption:   "deny",
			wantRejected: true,
		},
		{
			name:         "call_mcp_tool unoffered tool rejected",
			offered:      []tools.Tool{{Name: "read_note"}},
			toolName:     "call_mcp_tool",
			rawInput:     `{"ServerName":"duq","ToolName":"delete_note"}`,
			wantOption:   "deny",
			wantRejected: true,
		},
		{
			name:         "builtin tool rejected when tools offered",
			offered:      []tools.Tool{{Name: "read_note"}},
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
			rt := &runtime{offer: mcpbridge.Offer{Tools: tc.offered}, call: &call{session: "s"}}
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
