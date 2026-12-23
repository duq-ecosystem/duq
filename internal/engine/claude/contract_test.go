package claude

import (
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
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
// Duq's server of the MCP configuration of args lists. Each line is a line of the recording resumed, a model call that
// thinks and writes, with what the script says in place of what the model said: a model call starts with its input
// and cache counts and ends with its output count, unless the script has no usage, and the result line holds the sum
// of the calls. The two lines of a tool use are written by hand, as the Messages API names a block of a tool use
// (https://platform.claude.com/docs/en/build-with-claude/streaming): no recording holds a tool call, which needs
// Duq's bridge.
func play(t *testing.T, bridge *processtest.Bridge, args []string, script enginetest.Script) []string {
	t.Helper()
	session, listed := connect(t, bridge, args)
	rec := recorded(t, "resumed")
	lines := []string{line(t, rec, `"subtype":"init"`, nil), line(t, rec, `"subtype":"status"`, nil)}
	var sum struct{ in, out int64 }
	for _, call := range script.Calls {
		u := call.Usage
		sum.in, sum.out = sum.in+u.InputTokens, sum.out+u.OutputTokens
		lines = append(lines, line(t, rec, `"type":"message_start"`, func(l map[string]any) {
			counts(t, script, inner(t, l, "event", "message"), u.InputTokens-u.CacheReadInputTokens, u.CacheReadInputTokens, 1)
		}))
		if call.Reasoning != "" {
			lines = append(lines, line(t, rec, `"content_block":{"type":"thinking"`, nil),
				line(t, rec, `"type":"thinking_delta"`, func(l map[string]any) { inner(t, l, "event", "delta")["thinking"] = call.Reasoning }))
		}
		if call.Text != "" {
			lines = append(lines, line(t, rec, `"content_block":{"type":"text"`, nil),
				line(t, rec, `"type":"text_delta"`, func(l map[string]any) { inner(t, l, "event", "delta")["text"] = call.Text }))
		}
		for _, tc := range call.Tools {
			name := toolPrefix + tc.Name
			lines = append(lines,
				marshalled(t, map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_start", "content_block": map[string]any{"type": "tool_use", "name": name}}}),
				marshalled(t, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": name}}}}))
			if slices.Contains(listed, tc.Name) {
				if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.Name, Arguments: tc.Arguments}); err != nil {
					// The bridge has failed the step, which kills the CLI: it writes nothing more.
					return lines
				}
			}
		}
		lines = append(lines, line(t, rec, `"type":"message_delta"`, func(l map[string]any) {
			counts(t, script, inner(t, l, "event"), u.InputTokens-u.CacheReadInputTokens, u.CacheReadInputTokens, u.OutputTokens)
		}))
	}
	return append(lines, line(t, rec, `"type":"result"`, func(l map[string]any) {
		l["result"] = script.Last().Text
		counts(t, script, l, sum.in, 0, sum.out)
	}))
}

// counts gives holder, the value of a recorded line that holds a usage, the counts in place of the recorded ones, or
// no usage when the script has none.
func counts(t *testing.T, script enginetest.Script, holder map[string]any, input, cacheRead, output int64) {
	t.Helper()
	if script.NoUsage {
		delete(holder, "usage")
		return
	}
	usage := inner(t, holder, "usage")
	usage["input_tokens"], usage["cache_read_input_tokens"], usage["output_tokens"] = input, cacheRead, output
}

// inner returns the object at the path of keys in the value of a recorded line.
func inner(t *testing.T, value map[string]any, path ...string) map[string]any {
	t.Helper()
	for _, key := range path {
		object, ok := value[key].(map[string]any)
		if !ok {
			t.Fatalf("the recorded line holds %v at %s of %q; want an object", value[key], key, path)
		}
		value = object
	}
	return value
}

// line returns the first line of the recording rec that holds mark, changed by change when it is given.
func line(t *testing.T, rec []string, mark string, change func(map[string]any)) string {
	t.Helper()
	i := slices.IndexFunc(rec, func(l string) bool { return strings.Contains(l, mark) })
	if i < 0 {
		t.Fatalf("the recording holds no line with %s", mark)
	}
	if change == nil {
		return rec[i]
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(rec[i]), &value); err != nil {
		t.Fatalf("json.Unmarshal(%s) = %v; want nil", rec[i], err)
	}
	change(value)
	return marshalled(t, value)
}

// marshalled returns the value of a line as JSON.
func marshalled(t *testing.T, value map[string]any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%v) = %v; want nil", value, err)
	}
	return string(data)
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
