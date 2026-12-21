package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	t.Parallel()
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s"}`), &line); err != nil {
		t.Fatal(err)
	}
	if _, err := line.outcome("", nil); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("outcome returned %v, want %v", err, engine.ErrNoUsage)
	}
}

// exitLog returns a configuration whose log is written to the returned buffer.
func exitLog() (engine.Config, *bytes.Buffer) {
	var log bytes.Buffer
	return engine.Config{Log: slog.New(slog.NewJSONHandler(&log, nil))}, &log
}

// awaiting starts a process that runs until its input is closed or it is killed, and then closes its outputs.
func awaiting() (started, error) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	killed := make(chan struct{})
	var kill sync.Once
	return started{
		stdin: inW, stdout: outR,
		kill: func() error {
			kill.Do(func() { close(killed) })
			return nil
		},
		wait: func() error {
			read := make(chan error, 1)
			go func() {
				_, err := io.Copy(io.Discard, inR)
				read <- err
			}()
			select {
			case err := <-read:
				return errors.Join(err, outW.Close())
			case <-killed:
				return errors.Join(inR.Close(), <-read, outW.Close(), errors.New("signal: killed"))
			}
		},
	}, nil
}

// exiting starts a process that exits at once.
func exiting() (started, error) {
	_, inW := io.Pipe()
	outR, outW := io.Pipe()
	return started{
		stdin: inW, stdout: outR,
		kill: func() error { return nil },
		wait: outW.Close,
	}, nil
}

func TestEngineDoesNotReportAnExitItAskedFor(t *testing.T) {
	t.Parallel()
	cfg, log := exitLog()
	closed, err := launch(cfg.Log, awaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.close(); err != nil {
		t.Fatal(err)
	}
	stopped, err := launch(cfg.Log, awaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := stopped.stop(); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Fatalf("the log holds %q after a close and a stop", log.String())
	}
}

func TestEngineReportsAnExitItDidNotAskFor(t *testing.T) {
	t.Parallel()
	cfg, log := exitLog()
	p, err := launch(cfg.Log, exiting)
	if err != nil {
		t.Fatal(err)
	}
	<-p.exited
	if err := p.stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), `"msg":"engine exited"`) {
		t.Fatalf("the log holds %q, without the exit", log.String())
	}
}

// reports feeds the literal output lines to a progress and returns the messages it reported.
func reports(t *testing.T, lines ...string) []dialog.Message {
	t.Helper()
	var got []dialog.Message
	p := progress{watch: func(m dialog.Message) { got = append(got, m) }}
	for _, l := range lines {
		var line outputLine
		if err := json.Unmarshal([]byte(l), &line); err != nil {
			t.Fatal(err)
		}
		p.read(line)
	}
	return got
}

// said is an assistant message with a reasoning part when thought, and a text part when text is not empty.
func said(thought bool, reasoning, text string) dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if thought {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: reasoning})
	}
	if text != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	return m
}

func TestTheClaudeStreamLinesBecomeReports(t *testing.T) {
	t.Parallel()
	got := reports(t,
		`{"type":"stream_event","event":{"type":"message_start"}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}}`,
		`{"type":"system","subtype":"thinking_tokens","estimated_tokens":5}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Count"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"x"}}}`,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"Count"}]}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hel"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"lo"}}}`,
		`{"type":"system","subtype":"post_turn_summary"}`,
	)
	want := []dialog.Message{
		said(true, "", ""),
		said(true, "", ""),
		said(true, "Count", ""),
		said(true, "Count", "Hel"),
		said(true, "Count", "Hello"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the lines were reported as %v, want %v", got, want)
	}
}

func TestANewThoughtAfterTextShowsTheThinkingAgain(t *testing.T) {
	t.Parallel()
	got := reports(t,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Let me think."}}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"thinking","thinking":""}}}`,
	)
	want := []dialog.Message{said(false, "", "Let me think."), said(true, "", "")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the lines were reported as %v, want %v", got, want)
	}
}

func TestACallWithoutAWatcherReportsNothing(t *testing.T) {
	t.Parallel()
	var p progress
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hi"}}}`), &line); err != nil {
		t.Fatal(err)
	}
	p.read(line)
}

func TestTheClaudeCLIIsAskedForItsThinking(t *testing.T) {
	t.Parallel()
	args := arguments("claude-opus-5-5", "system", "session", true, "")
	for _, flag := range [][]string{{"--include-partial-messages"}, {"--thinking-display", "summarized"}} {
		i := slices.Index(args, flag[0])
		if i < 0 || !slices.Equal(args[i:i+len(flag)], flag) {
			t.Errorf("the arguments %q do not hold %q", args, flag)
		}
	}
	if slices.Contains(args, "--mcp-config") || slices.Contains(args, "--allowedTools") {
		t.Errorf("the arguments %q unexpectedly include MCP flags without tools", args)
	}
}

func TestTheClaudeCLIAllowsOnlyDuqMCPWhenToolsArePresent(t *testing.T) {
	t.Parallel()
	args := arguments("claude-opus-5-5", "system", "session", true, "/tmp/mcp.json")
	for _, flag := range [][]string{
		{"--tools", ""},
		{"--strict-mcp-config"},
		{"--mcp-config", "/tmp/mcp.json"},
		{"--allowedTools", "mcp__duq__*"},
	} {
		i := slices.Index(args, flag[0])
		if i < 0 || !slices.Equal(args[i:i+len(flag)], flag) {
			t.Errorf("the arguments %q do not hold %q", args, flag)
		}
	}
}

func TestWriteMCPConfigCreatesPrivateFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path, err := writeMCPConfig(dir, "http://127.0.0.1:4321/mcp", "Bearer secret-token")
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(dir, "claude", "mcp.json")
	if path != wantPath {
		t.Fatalf("path = %q, want %q", path, wantPath)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode = %o, want 600", mode)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a path in the test's temporary directory.
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		MCPServers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	srv, ok := got.MCPServers["duq"]
	if !ok || srv.Type != "http" || srv.URL != "http://127.0.0.1:4321/mcp" || srv.Headers["Authorization"] != "Bearer secret-token" {
		t.Fatalf("config = %+v", got)
	}
}

func TestProcessServesChecksMCPConfig(t *testing.T) {
	t.Parallel()
	cfg, _ := exitLog()
	p, err := launch(cfg.Log, awaiting)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p.close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	p.system = "sys"
	p.session = "s1"
	p.mcpConfig = "/tmp/mcp.json"
	if !p.serves("sys", "s1", "/tmp/mcp.json") {
		t.Fatal("expected serves=true when mcpConfig matches")
	}
	if p.serves("sys", "s1", "") {
		t.Fatal("expected serves=false when mcpConfig changed to empty")
	}
}

func pipedProcess(t *testing.T, lines ...string) (*Engine, *process) {
	t.Helper()
	cfg, _ := exitLog()
	p, err := launch(cfg.Log, awaiting)
	if err != nil {
		t.Fatal(err)
	}
	inR, outW := io.Pipe()
	p.stdout = inR
	p.out = bufio.NewReader(inR)
	e := &Engine{cfg: cfg, proc: p, bridge: mcpbridge.New()}
	go func() {
		defer func() {
			if err := outW.Close(); err != nil {
				t.Errorf("close writer: %v", err)
			}
		}()
		for _, line := range lines {
			if _, err := io.WriteString(outW, line+"\n"); err != nil {
				return
			}
		}
	}()
	return e, p
}

func TestCallAllowsDuqMCPToolUseAndRejectsOthers(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		hasTools bool
		toolName string
		wantErr  error
	}{
		{name: "duq tool allowed when tools offered", hasTools: true, toolName: "mcp__duq__read_note"},
		{name: "duq tool rejected when no tools offered", hasTools: false, toolName: "mcp__duq__read_note", wantErr: engine.ErrToolRejected},
		{name: "builtin tool rejected when tools offered", hasTools: true, toolName: "Bash", wantErr: engine.ErrToolRejected},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, p := pipedProcess(t,
				`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"`+tc.toolName+`"}]}}`,
				`{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`,
			)
			t.Cleanup(func() {
				if err := e.Close(); err != nil {
					t.Errorf("close: %v", err)
				}
			})
			reply, err := e.call(t.Context(), p, []string{"hi"}, nil, tc.hasTools)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got := reply.Message.Text(); got != "done" {
				t.Fatalf("text = %q, want done", got)
			}
		})
	}
}

// Pipeline: A reply has its parts in the port's order.
func TestOutcomePlacesToolPartsBetweenReasoningAndText(t *testing.T) {
	t.Parallel()
	var line outputLine
	data := `{"type":"result","result":"answer","stop_reason":"end_turn","session_id":"s","usage":{"input_tokens":3,"output_tokens":2}}`
	if err := json.Unmarshal([]byte(data), &line); err != nil {
		t.Fatal(err)
	}
	toolParts := []dialog.Part{
		{Type: dialog.ToolCall, ID: "1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a"}`)},
		{Type: dialog.ToolResponse, ID: "1", Name: "read_note", Content: "hi"},
	}
	reply, err := line.outcome("think", toolParts)
	if err != nil {
		t.Fatal(err)
	}
	want := []dialog.Part{
		{Type: dialog.Reasoning, Content: "think"},
		toolParts[0],
		toolParts[1],
		{Type: dialog.Text, Content: "answer"},
	}
	if !reflect.DeepEqual(reply.Message.Parts, want) {
		t.Fatalf("parts = %+v, want %+v", reply.Message.Parts, want)
	}
}

func TestTheClaudeCLIsCacheReadsBecomeTheCacheCount(t *testing.T) {
	t.Parallel()
	var line outputLine
	data := `{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s","usage":` +
		`{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":50}}`
	if err := json.Unmarshal([]byte(data), &line); err != nil {
		t.Fatal(err)
	}
	reply, err := line.outcome("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := (dialog.Usage{InputTokens: 1120, OutputTokens: 50, CacheReadInputTokens: 1000}); reply.Usage != want {
		t.Fatalf("the usage is %+v, want %+v", reply.Usage, want)
	}
}
