package claude

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// ended is the result line of a call that ended well.
const ended = `{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`

// done is the line of the model's text done.
const done = `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}}`

// result is the lines of a call whose model wrote done and that ended well.
const result = done + "\n" + ended

// hello is a request of one user message.
var hello = engine.Request{System: "system", Messages: []dialog.Message{dialog.TextMessage(dialog.User, "hi")}}

// started is a command the engine started: its arguments and environment.
type started struct{ args, env []string }

// scripted returns an engine with the credentials whose n-th start of the CLI runs a process that writes the lines of
// the n-th script to its output, and the commands it started.
func scripted(t *testing.T, credentials adapter.Credentials, scripts ...[]string) (*Engine, *[]started) {
	t.Helper()
	e := newEngine(adapter.Config{
		Model: "model", Timeout: time.Minute, Log: slog.New(slog.DiscardHandler), Credentials: credentials,
		Place: adapter.Place{Command: "/runtime/claude", Dir: t.TempDir()},
	}, (&processtest.Bridge{}).Listen)
	var commands []started
	e.Start = processtest.Spawn(func(args, env []string) *process.Process {
		proc, out := processtest.Awaiting(e.Config.Log, io.Discard)
		go writeLines(out, scripts[len(commands)])
		commands = append(commands, started{args, env})
		return proc
	})
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return e, &commands
}

// writeLines writes each line to out until out is closed.
func writeLines(out io.Writer, lines []string) {
	for _, line := range lines {
		if _, err := io.WriteString(out, line+"\n"); err != nil {
			return
		}
	}
}

func TestAStepIsTheAnswerOfTheCLIsResultOrTheErrorItNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		script []string
		want   engine.Reply
		err    error
	}{
		{
			name: "answer_with_streamed_reasoning",
			script: []string{
				`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Count"}}}`, result,
			},
			want: engine.Reply{Message: engine.Message(true, "Count", "done"), Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}, Session: "s1"},
		},
		{
			name: "cache_reads_in_the_input",
			script: []string{done, `{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":` +
				`{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":50}}`},
			want: engine.Reply{Message: engine.Message(false, "", "done"), Usage: dialog.Usage{InputTokens: 1120, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"},
		},
		{
			name:   "no_text_the_application_decides_on",
			script: []string{`{"type":"result","result":"","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`},
			want:   engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}, Session: "s1"},
		},
		{name: "no_usage", script: []string{`{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1"}`}, err: engine.ErrNoUsage},
		{name: "cut_off", script: []string{`{"type":"result","result":"do","stop_reason":"max_tokens","session_id":"s1"}`}, err: engine.ErrCutOff},
		{name: "usage_limit", script: []string{`{"type":"assistant","error":"rate_limit","message":{"content":[]}}`, `{"type":"result","is_error":true}`}, err: errLimit},
		{
			name:   "tool_when_none_offered",
			script: []string{`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__duq__read_note"}]}}`, result},
			err:    engine.ErrToolRejected,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, _ := scripted(t, enginetest.Kept("token"), c.script)
			reply, err := e.Step(t.Context(), hello)
			if !errors.Is(err, c.err) || !reflect.DeepEqual(reply, c.want) {
				t.Errorf("Step(hello) = %+v, %v; want %+v, %v", reply, err, c.want, c.err)
			}
		})
	}
}

func TestASessionTheCLIDoesNotHaveIsReplacedByANewOne(t *testing.T) {
	t.Parallel()
	e, commands := scripted(t, enginetest.Kept("token"),
		[]string{`{"type":"result","startup_failure_reason":"resume_target_not_found"}`}, []string{result})
	req := hello
	req.Session = "lost"

	reply, err := e.Step(t.Context(), req)

	if err != nil || reply.Session != "s1" || len(*commands) != 2 ||
		!slices.Contains((*commands)[0].args, "--resume") || !slices.Contains((*commands)[1].args, "--session-id") {
		t.Errorf("Step(req) of a lost session = %+v, %v after the starts %q; want the answer s1 of a resumed then a new session", reply, err, *commands)
	}
}

func TestATokenTheCLIRefusesIsRemovedAndTheEngineSignedOut(t *testing.T) {
	t.Parallel()
	credentials := enginetest.Kept("token")
	e, commands := scripted(t, credentials,
		[]string{`{"type":"assistant","error":"authentication_failed","message":{"content":[]}}`, `{"type":"result","is_error":true}`})

	_, err := e.Step(t.Context(), hello)

	_, kept, loadErr := credentials.Load(t.Context())
	if !errors.Is(err, engine.ErrSignedOut) || kept || loadErr != nil || len(*commands) != 1 || !slices.Contains((*commands)[0].env, "CLAUDE_CODE_OAUTH_TOKEN=token") {
		t.Errorf("Step(hello) = %v, the token kept %v, %v, after the starts %q; want %v, the token removed and one start with it", err, kept, loadErr, *commands, engine.ErrSignedOut)
	}
}

func TestAStepWithoutAKeptTokenIsSignedOutAndStartsNothing(t *testing.T) {
	t.Parallel()
	e, commands := scripted(t, &enginetest.Credentials{})
	if _, err := e.Step(t.Context(), hello); !errors.Is(err, engine.ErrSignedOut) || len(*commands) != 0 {
		t.Errorf("Step(hello) = %v and started %d processes; want %v and none", err, len(*commands), engine.ErrSignedOut)
	}
}

// reports returns the messages a step whose CLI writes the lines and a result reports to its watch.
func reports(t *testing.T, lines ...string) []dialog.Message {
	t.Helper()
	e, _ := scripted(t, enginetest.Kept("token"), append(lines, ended))
	var got []dialog.Message
	req := hello
	req.Watch = func(m dialog.Message) { got = append(got, m) }
	if _, err := e.Step(t.Context(), req); err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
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
		t.Errorf("Step reported the lines as %v; want %v", got, want)
	}
}

func TestANewThoughtAfterAToolUseShowsTheThinkingWithoutTheText(t *testing.T) {
	t.Parallel()
	got := reports(t,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Let me think."}}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","name":"mcp__duq__read_note"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}}`,
	)
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "Let me think."}}},
		{Role: dialog.Assistant},
		{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Reasoning}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step reported the lines as %v; want %v", got, want)
	}
}

// offering returns an engine whose CLI, when it is given Duq's MCP configuration, calls read_note through it as the
// configuration names, then reports a use of the tool used; the provider whose tools a step offers; and the arguments
// of every start.
func offering(t *testing.T, used string) (*Engine, *toolstest.Memory, *[][]string) {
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
		go func() {
			lines := []string{result}
			if i := slices.Index(args, "--mcp-config"); i >= 0 {
				callThrough(t, bridge, args[i+1])
				lines = append([]string{`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"` + used + `"}]}}`}, lines...)
			}
			writeLines(out, lines)
		}()
		return proc
	})
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "body of " + string(args)}, nil
	})
	return e, provider, &starts
}

// callThrough calls read_note as the CLI does, through the server of the MCP configuration at path.
func callThrough(t *testing.T, bridge *processtest.Bridge, path string) {
	t.Helper()
	var config struct {
		MCPServers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a path in the test's temporary directory.
	if err == nil {
		err = json.Unmarshal(data, &config)
	}
	duq := config.MCPServers["duq"]
	if err != nil || len(config.MCPServers) != 1 || duq.Type != "http" {
		t.Errorf("the MCP configuration is %s, %v; want Duq's server alone, of type http", data, err)
		return
	}
	if err := call(t.Context(), bridge.Client(duq.Headers["Authorization"]), duq.URL); err != nil {
		t.Errorf("the call through the MCP configuration failed: %v", err)
	}
}

// call calls read_note with the path a.md as a runtime whose HTTP client is client, at url.
func call(ctx context.Context, client *http.Client, url string) error {
	session, err := mcp.NewClient(&mcp.Implementation{Name: "runtime"}, nil).Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: url, HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		return err
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": "a.md"}})
	return errors.Join(err, session.Close())
}

// Pipeline: The tools of a step reach the runtime of a test through Step.
func TestAStepOffersDuqsToolsToTheCLIInAConfigurationOfItsOwnerOnly(t *testing.T) {
	t.Parallel()
	e, provider, starts := offering(t, "mcp__duq__read_note")
	reply, err := e.Step(t.Context(), engine.Request{System: "system", Messages: hello.Messages, Tools: provider})
	if err != nil {
		t.Fatalf("Step(req) with tools = %v; want nil", err)
	}
	if _, err := e.Step(t.Context(), hello); err != nil {
		t.Fatalf("Step(hello) = %v; want nil", err)
	}

	path := filepath.Join(e.Config.Place.Dir, "claude", "mcp.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(%q): %v", path, err)
	}
	parts := reply.Message.Parts
	if info.Mode().Perm() != 0o600 || len(*starts) != 2 || len((*starts)[0]) < 4 ||
		!slices.Equal((*starts)[0][len((*starts)[0])-4:], []string{"--mcp-config", path, "--allowedTools", "mcp__duq__*"}) ||
		slices.Contains((*starts)[1], "--mcp-config") {
		t.Errorf("Step wrote the configuration of mode %o and started the CLI with %q; want mode 600, named with tools only", info.Mode().Perm(), *starts)
	}
	if len(parts) != 3 || parts[0].Name != "read_note" || parts[1].Content != `body of {"path":"a.md"}` || len(provider.Calls()) != 1 {
		t.Errorf("Step(req) with tools returned the parts %+v and called the provider %d times; want the call of read_note, its response, the text and one call", parts, len(provider.Calls()))
	}
}

func TestTheCLIMayUseOnlyDuqsToolsWhenTheyAreOffered(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool string
		want error
	}{
		{tool: "mcp__duq__read_note"},
		{tool: "Bash", want: engine.ErrToolRejected},
	} {
		e, provider, _ := offering(t, tc.tool)
		if _, err := e.Step(t.Context(), engine.Request{System: "system", Messages: hello.Messages, Tools: provider}); !errors.Is(err, tc.want) {
			t.Errorf("Step(req) with tools, the CLI using %s, = %v; want %v", tc.tool, err, tc.want)
		}
	}
}
