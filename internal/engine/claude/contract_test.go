package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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

// input is what the adapter wrote to a CLI's input, one line each.
type input chan []byte

// Write takes one line: the adapter writes each whole.
func (in input) Write(line []byte) (int, error) {
	in <- bytes.Clone(line)
	return len(line), nil
}

// playing returns an engine whose every start of the CLI runs a process that plays the script for each step, and the
// arguments of every start.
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
		// The adapter writes no more lines than the messages of a case before the CLI reads them.
		in := make(input, 8)
		proc, out := processtest.Awaiting(e.Config.Log, in)
		go func() {
			p := &player{script: script, bridge: bridge, in: in, out: out, recording: recorded(t, "resumed")}
			p.play(t, args)
		}()
		t.Cleanup(func() {
			if err := proc.Stop(); err != nil {
				t.Errorf("stopping the CLI: %v", err)
			}
			close(in)
		})
		return proc
	})
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return e, &starts
}

// player is the CLI of a test: it answers each message that begins a step with the script. Each line it writes is a line
// of the recording resumed, a model call that thinks and writes, or of joined-answer, a message written back, with what
// the script says in place of what the recorded one says: a model call starts with its input and cache counts and ends
// with its output count, unless the script has no usage, and a result line holds the sum of the calls. The two lines of a
// tool use are written by hand, as the Messages API names a block of a tool use
// (https://platform.claude.com/docs/en/build-with-claude/streaming).
type player struct {
	script    enginetest.Script
	bridge    *processtest.Bridge
	in        input
	out       io.Writer
	recording []string
	// session is the CLI's session with Duq's server, and listed are the names of the tools it lists.
	session *mcp.ClientSession
	listed  []string
	// input, cacheCreate, cacheRead, output, and reasoning are the sums of the counts of the step's model calls.
	input, cacheCreate, cacheRead, output, reasoning int64
	msgSeq                                           int
}

// play plays the script for every message that begins a step, until the CLI is stopped.
func (p *player) play(t *testing.T, args []string) {
	t.Helper()
	p.session, p.listed = connect(t, p.bridge, args)
	for first := range p.in {
		p.input, p.cacheCreate, p.cacheRead, p.output, p.reasoning = 0, 0, 0, 0, 0
		written := p.write(line(t, p.recording, `"subtype":"init"`, nil), line(t, p.recording, `"subtype":"status"`, nil), writtenBack(t, texts(t, first)...))
		for i := 0; written && i < len(p.script.Calls); i++ {
			written = p.takes(t, i) && p.write(p.model(t, p.script.Calls[i])...) && p.calls(t, p.script.Calls[i])
		}
		if !written || !p.write(p.result(t, p.script.Last())) {
			return
		}
	}
}

// write writes the lines and reports whether the output took them.
func (p *player) write(lines ...string) bool {
	for _, l := range lines {
		if _, err := io.WriteString(p.out, l+"\n"); err != nil {
			return false
		}
	}
	return true
}

// takes takes the messages the model call i reads, once they came, and writes them back as the CLI does: after a tool's
// result each on a line of its own, and after an answer all on one line, behind the result of that answer.
func (p *player) takes(t *testing.T, i int) bool {
	t.Helper()
	want := p.script.Calls[i].Joined
	if len(want) == 0 {
		return true
	}
	var got []string
	for range want {
		message, open := <-p.in
		if !open {
			return false
		}
		got = append(got, texts(t, message)...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the CLI was given the messages %q during the step; want %q", got, want)
	}
	if p.script.Answered(i) {
		return p.write(p.result(t, p.script.Calls[i-1]), writtenBack(t, got...))
	}
	for _, text := range got {
		if !p.write(writtenBack(t, text)) {
			return false
		}
	}
	return true
}

// model returns the lines of the model call.
func (p *player) model(t *testing.T, call enginetest.Call) []string {
	t.Helper()
	u := call.Usage
	uncached := u.InputTokens - u.CacheReadInputTokens - u.CacheCreationInputTokens
	p.input += uncached
	p.cacheCreate += u.CacheCreationInputTokens
	p.cacheRead += u.CacheReadInputTokens
	p.output += u.OutputTokens
	p.reasoning += u.ReasoningOutputTokens
	p.msgSeq++
	msgID := fmt.Sprintf("msg_%d", p.msgSeq)
	lines := []string{line(t, p.recording, `"type":"message_start"`, func(l map[string]any) {
		msg := inner(t, l, "event", "message")
		msg["id"] = msgID
		counts(t, p.script, msg, uncached, u.CacheCreationInputTokens, u.CacheReadInputTokens, 1, 0)
	})}
	if call.Reasoning != "" {
		lines = append(lines, line(t, p.recording, `"content_block":{"type":"thinking"`, nil),
			line(t, p.recording, `"type":"thinking_delta"`, func(l map[string]any) { inner(t, l, "event", "delta")["thinking"] = call.Reasoning }))
	}
	if call.Text != "" {
		lines = append(lines, line(t, p.recording, `"content_block":{"type":"text"`, nil),
			line(t, p.recording, `"type":"text_delta"`, func(l map[string]any) { inner(t, l, "event", "delta")["text"] = call.Text }))
	}
	for _, tc := range call.Tools {
		name := toolPrefix + tc.Name
		lines = append(lines,
			marshalled(t, map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_start", "content_block": map[string]any{"type": "tool_use", "name": name}}}),
			marshalled(t, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": name}}}}))
	}
	return append(lines, line(t, p.recording, `"type":"message_delta"`, func(l map[string]any) {
		counts(t, p.script, inner(t, l, "event"), uncached, u.CacheCreationInputTokens, u.CacheReadInputTokens, u.OutputTokens, u.ReasoningOutputTokens)
	}))
}

// calls calls, as the CLI does, every tool of the model call that Duq's server lists, concurrently. It reports whether
// the step goes on: a call the bridge fails has failed the step, which kills the CLI.
func (p *player) calls(t *testing.T, call enginetest.Call) bool {
	t.Helper()
	var wg sync.WaitGroup
	var failed atomic.Bool
	for _, tc := range call.Tools {
		if !slices.Contains(p.listed, tc.Name) {
			continue
		}
		wg.Add(1)
		go func(tc enginetest.ToolCall) {
			defer wg.Done()
			if _, err := p.session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.Name, Arguments: tc.Arguments}); err != nil {
				failed.Store(true)
			}
		}(tc)
	}
	wg.Wait()
	return !failed.Load()
}

// result returns the result line of the step so far, whose last model call is call.
func (p *player) result(t *testing.T, call enginetest.Call) string {
	t.Helper()
	return line(t, p.recording, `"type":"result"`, func(l map[string]any) {
		l["result"] = call.Text
		counts(t, p.script, l, p.input, p.cacheCreate, p.cacheRead, p.output, p.reasoning)
	})
}

// texts returns the texts of the user message of a line.
func texts(t *testing.T, line []byte) []string {
	t.Helper()
	var message userLine
	if err := json.Unmarshal(line, &message); err != nil {
		t.Errorf("the CLI was given the line %q: %v", line, err)
	}
	out := make([]string, 0, len(message.Message.Content))
	for _, block := range message.Message.Content {
		out = append(out, block.Text)
	}
	return out
}

// writtenBack returns the line in which the CLI writes back the messages of the texts, a line of the recording
// joined-answer.
func writtenBack(t *testing.T, texts ...string) string {
	t.Helper()
	recording := exchanged(t, "joined-answer")
	lines := make([]string, len(recording))
	for i, l := range recording {
		lines[i] = string(l.Message)
	}
	return line(t, lines, `"isReplay":true`, func(l map[string]any) {
		blocks := make([]any, len(texts))
		for i, text := range texts {
			blocks[i] = map[string]any{"type": "text", "text": text}
		}
		inner(t, l, "message")["content"] = blocks
	})
}

// counts gives holder, the value of a recorded line that holds a usage, the counts in place of the recorded ones, or
// no usage when the script has none.
func counts(t *testing.T, script enginetest.Script, holder map[string]any, input, cacheCreate, cacheRead, output, thinking int64) {
	t.Helper()
	if script.NoUsage {
		delete(holder, "usage")
		return
	}
	usage := inner(t, holder, "usage")
	usage["input_tokens"] = input
	usage["cache_creation_input_tokens"] = cacheCreate
	usage["cache_read_input_tokens"] = cacheRead
	usage["output_tokens"] = output
	usage["output_tokens_details"] = map[string]any{"thinking_tokens": thinking}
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
