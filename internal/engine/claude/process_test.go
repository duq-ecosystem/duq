package claude

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
)

// result is a result line of a call that ended well.
const result = `{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`

// outcomeOf returns the outcome of the literal result line.
func outcomeOf(t *testing.T, data string) (process.Answer, error) {
	t.Helper()
	var line outputLine
	if err := json.Unmarshal([]byte(data), &line); err != nil {
		t.Fatal(err)
	}
	return line.outcome("")
}

func TestAnAnswerWithoutUsageFailsTheCall(t *testing.T) {
	t.Parallel()
	if _, err := outcomeOf(t, `{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s"}`); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("outcome returned %v, want %v", err, engine.ErrNoUsage)
	}
}

func TestTheClaudeCLIsCacheReadsBecomeTheCacheCount(t *testing.T) {
	t.Parallel()
	answer, err := outcomeOf(t, `{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s","usage":`+
		`{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":50}}`)
	if want := (dialog.Usage{InputTokens: 1120, OutputTokens: 50, CacheReadInputTokens: 1000}); err != nil || answer.Usage != want {
		t.Fatalf("the usage is %+v, %v; want %+v", answer.Usage, err, want)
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
	thinking := dialog.Part{Type: dialog.Reasoning}
	count := dialog.Part{Type: dialog.Reasoning, Content: "Count"}
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{thinking}},
		{Role: dialog.Assistant, Parts: []dialog.Part{thinking}},
		{Role: dialog.Assistant, Parts: []dialog.Part{count}},
		{Role: dialog.Assistant, Parts: []dialog.Part{count, {Type: dialog.Text, Content: "Hel"}}},
		{Role: dialog.Assistant, Parts: []dialog.Part{count, {Type: dialog.Text, Content: "Hello"}}},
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
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "Let me think."}}},
		{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Reasoning}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the lines were reported as %v, want %v", got, want)
	}
}

func TestTheMCPFlagsArePassedExactlyWhenAConfigurationIsGiven(t *testing.T) {
	t.Parallel()
	cfg := adapter.Config{Model: "model", Place: adapter.Place{Dir: "/d"}}
	without := arguments(cfg, run{system: "system", session: "s"}, true)
	with := arguments(cfg, run{system: "system", session: "s", tools: true}, true)
	if slices.Contains(without, "--mcp-config") || !slices.Equal(with[len(without):], []string{"--mcp-config", "/d/claude/mcp.json", "--allowedTools", "mcp__duq__*"}) {
		t.Fatalf("the arguments are %q without a configuration and %q with one", without, with)
	}
}

func TestTheMCPConfigurationNamesTheBridgeInAFileOfItsOwnerOnly(t *testing.T) {
	t.Parallel()
	cfg := adapter.Config{Place: adapter.Place{Dir: t.TempDir()}}
	path := filepath.Join(cfg.Place.Dir, "claude", "mcp.json")
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeMCPConfig(cfg, "http://127.0.0.1:4321/mcp", "Bearer secret-token"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a path in the test's temporary directory.
	want := `{"mcpServers":{"duq":{"type":"http","url":"http://127.0.0.1:4321/mcp","headers":{"Authorization":"Bearer secret-token"}}}}`
	if err != nil || string(data) != want || info.Mode().Perm() != 0o600 {
		t.Fatalf("the file %s of mode %o holds %s, %v; want %s of mode 600", path, info.Mode().Perm(), data, err, want)
	}
}

// piped returns an engine and a process of the CLI that writes the lines to its output and offers tools when
// withTools.
func piped(t *testing.T, withTools bool, lines ...string) (*Engine, *cli) {
	t.Helper()
	e := newEngine(adapter.Config{Log: slog.New(slog.DiscardHandler)})
	proc, out := processtest.Awaiting(e.cfg.Log)
	p := &cli{run: run{tools: withTools}, proc: proc, out: bufio.NewReader(proc.Stdout)}
	go func() {
		for _, line := range lines {
			if _, err := io.WriteString(out, line+"\n"); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		if err := errors.Join(proc.Stop(), e.Close()); err != nil {
			t.Errorf("stop: %v", err)
		}
	})
	return e, p
}

func TestTheCLIMayUseOnlyDuqsToolsAndOnlyWhenTheyAreOffered(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		withTools bool
		tool      string
		want      error
	}{
		{withTools: true, tool: "mcp__duq__read_note"},
		{withTools: false, tool: "mcp__duq__read_note", want: engine.ErrToolRejected},
		{withTools: true, tool: "Bash", want: engine.ErrToolRejected},
	} {
		e, p := piped(t, tc.withTools, `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"`+tc.tool+`"}]}}`, result)
		if _, err := e.call(t.Context(), p, []string{"hi"}, nil); !errors.Is(err, tc.want) {
			t.Errorf("a use of %s with tools offered %v ended with %v, want %v", tc.tool, tc.withTools, err, tc.want)
		}
	}
}

func TestTheReasoningOfACallWithoutAWatcherIsTheStreamed(t *testing.T) {
	t.Parallel()
	e, p := piped(t, false,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Count"}}}`,
		result,
	)

	answer, err := e.call(t.Context(), p, []string{"hi"}, nil)

	if err != nil || answer.Reasoning != "Count" || answer.Text != "done" {
		t.Fatalf("call returned %+v, %v; want the reasoning Count and the text done", answer, err)
	}
}
