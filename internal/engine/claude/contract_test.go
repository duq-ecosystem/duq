package claude

import (
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
)

// playing returns an engine whose every start of the CLI runs a process that plays the script, and the arguments of
// every start.
func playing(t *testing.T, script enginetest.Script) (*Engine, *[][]string) {
	t.Helper()
	bridge := &processtest.Bridge{}
	e := newEngine(adapter.Config{
		Model: "model", Timeout: time.Minute, Log: slog.New(slog.DiscardHandler), Credentials: enginetest.Kept("token"),
		Place: adapter.Place{Command: "/runtime/claude", Dir: t.TempDir()},
	}, bridge.Listen)
	var starts [][]string
	e.Start = processtest.Spawn(func(args, _ []string) *process.Process {
		starts = append(starts, args)
		proc, out := processtest.Awaiting(e.Config.Log, io.Discard)
		go func() { writeLines(out, play(t, bridge, args, script)) }()
		return proc
	})
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return e, &starts
}

// play returns the lines of the CLI's stream of the script, calling, as the CLI does, every tool of the script that
// Duq's server of the MCP configuration of args lists: each model call starts with its input and cache counts and
// ends with its output count, unless the script has no usage, and the result line holds the sum of the calls.
func play(t *testing.T, bridge *processtest.Bridge, args []string, script enginetest.Script) []string {
	t.Helper()
	session, listed := connect(t, bridge, args)
	var lines []any
	var sum struct{ in, out int64 }
	for _, call := range script.Calls {
		u := call.Usage
		sum.in, sum.out = sum.in+u.InputTokens, sum.out+u.OutputTokens
		started := map[string]any{"type": "message_start", "message": map[string]any{}}
		if !script.NoUsage {
			started["message"] = map[string]any{"usage": map[string]any{
				"input_tokens": u.InputTokens - u.CacheReadInputTokens, "cache_read_input_tokens": u.CacheReadInputTokens, "output_tokens": 1,
			}}
		}
		lines = append(lines, event(started))
		if call.Reasoning != "" {
			lines = append(lines, event(map[string]any{"type": "content_block_start", "content_block": map[string]any{"type": "thinking"}}),
				event(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "thinking_delta", "thinking": call.Reasoning}}))
		}
		if call.Text != "" {
			lines = append(lines, event(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": call.Text}}))
		}
		for _, tc := range call.Tools {
			name := toolPrefix + tc.Name
			lines = append(lines, event(map[string]any{"type": "content_block_start", "content_block": map[string]any{"type": "tool_use", "name": name}}),
				map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": name}}}})
			if slices.Contains(listed, tc.Name) {
				if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.Name, Arguments: tc.Arguments}); err != nil {
					// The bridge has failed the step, which kills the CLI: it writes nothing more.
					return marshalled(t, lines)
				}
			}
		}
		ended := map[string]any{"type": "message_delta"}
		if !script.NoUsage {
			ended["usage"] = map[string]any{"output_tokens": u.OutputTokens}
		}
		lines = append(lines, event(ended))
	}
	result := map[string]any{"type": "result", "result": script.Last().Text, "stop_reason": "end_turn", "session_id": "s1"}
	if !script.NoUsage {
		result["usage"] = map[string]any{"input_tokens": sum.in, "output_tokens": sum.out}
	}
	return marshalled(t, append(lines, result))
}

// event returns the stream_event line of the model's event e.
func event(e map[string]any) map[string]any {
	return map[string]any{"type": "stream_event", "event": e}
}

// marshalled returns the lines as JSON.
func marshalled(t *testing.T, lines []any) []string {
	t.Helper()
	out := make([]string, len(lines))
	for i, line := range lines {
		data, err := json.Marshal(line)
		if err != nil {
			t.Fatalf("json.Marshal(%v) = %v; want nil", line, err)
		}
		out[i] = string(data)
	}
	return out
}

// connect returns the session of the CLI with Duq's server of the MCP configuration args name, and the names of the
// tools it lists; without one, no session and no name.
func connect(t *testing.T, bridge *processtest.Bridge, args []string) (*mcp.ClientSession, []string) {
	t.Helper()
	i := slices.Index(args, "--mcp-config")
	if i < 0 {
		return nil, nil
	}
	var config struct {
		MCPServers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	data, err := os.ReadFile(args[i+1])
	if err == nil {
		err = json.Unmarshal(data, &config)
	}
	duq := config.MCPServers[mcpbridge.ServerName]
	if err != nil || len(config.MCPServers) != 1 || duq.Type != "http" {
		t.Errorf("the MCP configuration is %s, %v; want Duq's server alone, of type http", data, err)
		return nil, nil
	}
	session, err := bridge.Connect(t.Context(), duq.URL, duq.Headers["Authorization"])
	if err != nil {
		t.Errorf("connecting to %s: %v", duq.URL, err)
		return nil, nil
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("closing the CLI's session: %v", err)
		}
	})
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Errorf("listing the tools: %v", err)
		return session, nil
	}
	names := make([]string, len(listed.Tools))
	for j, tool := range listed.Tools {
		names[j] = tool.Name
	}
	return session, names
}

// Pipeline: Every implementation of the engine port passes the one suite.
func TestTheClaudeEngineKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(t *testing.T, script enginetest.Script) engine.Engine {
		t.Helper()
		e, _ := playing(t, script)
		return e
	})
}
