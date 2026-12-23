package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

// play plays the script in the prompt of the session as the runtime does: per model call, its thought and message
// chunks, then a usage update that holds, under _meta.antigravity.turnUsage, the counts of the prompt's model calls so
// far added together, and for each of its tools a permission request of the tool's name behind mcp_duq_, then, when
// it is allowed, the call through the server of the session request; the prompt ends with the counts of all its model
// calls added together, unless the script has none.
func (a *acpAgent) play(ctx context.Context, session acp.SessionId) (acp.PromptResponse, error) {
	sum := acp.Usage{CachedReadTokens: acp.Ptr[int64](0)}
	for _, call := range a.script.Calls {
		var updates []acp.SessionUpdate
		if call.Reasoning != "" {
			updates = append(updates, acp.UpdateAgentThoughtText(call.Reasoning))
		}
		if call.Text != "" {
			updates = append(updates, acp.UpdateAgentMessageText(call.Text))
		}
		if !a.script.NoUsage {
			sum.InputTokens += call.Usage.InputTokens - call.Usage.CacheReadInputTokens
			sum.OutputTokens += call.Usage.OutputTokens
			*sum.CachedReadTokens += call.Usage.CacheReadInputTokens
			meta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": sum}})
			if err != nil {
				return acp.PromptResponse{}, err
			}
			updates = append(updates, acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: meta}})
		}
		for _, u := range updates {
			if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: session, Update: u}); err != nil {
				return acp.PromptResponse{}, err
			}
		}
		for _, tc := range call.Tools {
			allowed, err := a.ask(ctx, session, "mcp_duq_"+tc.Name)
			if err == nil && allowed {
				err = a.callTool(ctx, tc.Name, tc.Arguments)
			}
			if err != nil {
				return acp.PromptResponse{}, err
			}
		}
	}
	if a.script.NoUsage {
		return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &sum}, nil
}

// ask asks the adapter's permission for a call of the tool named name, and reports whether it was allowed.
func (a *acpAgent) ask(ctx context.Context, session acp.SessionId, name string) (bool, error) {
	resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: session,
		ToolCall:  acp.ToolCallUpdate{ToolCallId: "t1", Name: acp.PatchSet(name)},
		Options: []acp.PermissionOption{
			{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
			{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
		},
	})
	if err != nil {
		return false, err
	}
	a.mu.Lock()
	a.answers = append(a.answers, string(resp.Outcome.Selected.OptionId))
	a.mu.Unlock()
	return resp.Outcome.Selected.OptionId == "allow", nil
}

// callTool calls the tool named name with the arguments through Duq's server as the last session request names it.
func (a *acpAgent) callTool(ctx context.Context, name string, arguments json.RawMessage) error {
	a.mu.Lock()
	servers := a.servers[len(a.servers)-1]
	a.mu.Unlock()
	if len(servers) != 1 || servers[0].Http == nil || len(servers[0].Http.Headers) != 1 {
		return errors.New("the session request names no server of Duq")
	}
	server := servers[0].Http
	session, err := a.bridge.Connect(ctx, server.Url, server.Headers[0].Value)
	if err != nil {
		return err
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	return errors.Join(err, session.Close())
}

// Pipeline: Every implementation of the engine port passes the one suite.
// Pipeline: The Antigravity engine does not join the text around a tool call.
func TestTheAntigravityEngineKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(t *testing.T, script enginetest.Script) engine.Engine {
		t.Helper()
		e, _ := served(t, &acpAgent{script: &script})
		return e
	})
}
