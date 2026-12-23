package claude

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// The lines below are written by hand, in the form of the recording answer, for the streams no recording holds: they
// keep of a recorded line only what the adapter reads.

// begun is the start of a model call of 5 input tokens.
const begun = `{"type":"stream_event","event":{"type":"message_start","message":{"usage":{"input_tokens":5,"output_tokens":1}}}}`

// counted is the end of a model call of 2 output tokens.
const counted = `{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}}`

// ended is the result line of a call that ended well.
const ended = `{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`

// done is the line of the model's text done.
const done = `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}}`

// hello is a request of one user message.
var hello = engine.Request{System: "system", Messages: []dialog.Message{dialog.TextMessage(dialog.User, "hi")}}

// started is a command the engine started: its arguments and environment.
type started struct{ args, env []string }

// scripted returns an engine with the credentials whose n-th start of the CLI runs a process that writes the lines of
// the n-th script to its output, and the commands it started.
func scripted(t *testing.T, credentials adapter.Credentials, scripts ...[]string) (*Engine, *[]started) {
	t.Helper()
	return writing(t, credentials, func(n int, out *io.PipeWriter) { writeLines(out, scripts[n]) })
}

// writing returns an engine with the credentials whose n-th start of the CLI runs a process whose output write
// writes, and the commands it started.
func writing(t *testing.T, credentials adapter.Credentials, write func(n int, out *io.PipeWriter)) (*Engine, *[]started) {
	t.Helper()
	e := newEngine(adapter.Config{
		Model: "model", Timeout: time.Minute, Log: slog.New(slog.DiscardHandler), Credentials: credentials,
		Place: adapter.Place{Command: "/runtime/claude", Dir: t.TempDir()},
	}, (&processtest.Bridge{}).Listen)
	var commands []started
	e.Start = processtest.Spawn(func(args, env []string) *process.Process {
		proc, out := processtest.Awaiting(e.Config.Log, io.Discard)
		go write(len(commands), out)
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
			// Pipeline: the Claude CLI's cache reads become the cache count.
			name: "cache_reads_in_the_input",
			script: []string{
				`{"type":"stream_event","event":{"type":"message_start","message":{"usage":` +
					`{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":1}}}}`,
				done, `{"type":"stream_event","event":{"type":"message_delta","usage":{"output_tokens":50}}}`, ended,
			},
			want: engine.Reply{Message: engine.Message(false, "", "done"), Usage: dialog.Usage{InputTokens: 1120, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"},
		},
		{
			// Pipeline: The Claude engine reports its last model call and not the result's sum.
			name: "the_last_model_call_and_not_the_results_sum",
			script: []string{
				`{"type":"stream_event","event":{"type":"message_start","message":{"usage":{"input_tokens":100,"output_tokens":1}}}}`,
				`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"mcp__duq__read_note"}}}`,
				`{"type":"stream_event","event":{"type":"message_delta","usage":{"output_tokens":20}}}`,
				`{"type":"stream_event","event":{"type":"message_start","message":{"usage":{"input_tokens":40,"cache_read_input_tokens":100,"output_tokens":1}}}}`,
				done, `{"type":"stream_event","event":{"type":"message_delta","usage":{"output_tokens":10}}}`,
				`{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":240,"output_tokens":30}}`,
			},
			want: engine.Reply{Message: engine.Message(false, "", "done"), Usage: dialog.Usage{InputTokens: 140, OutputTokens: 10, CacheReadInputTokens: 100}, Session: "s1"},
		},
		{
			name:   "no_text_the_application_decides_on",
			script: []string{begun, counted, `{"type":"result","result":"","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`},
			want:   engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}, Session: "s1"},
		},
		{
			// Pipeline: A model call the Claude CLI repeats by itself is answered.
			// The CLI announces a repeated call in a system line that names the error's category
			// (https://code.claude.com/docs/en/headless#handle-api-retries).
			name: "a_call_the_cli_repeats",
			script: []string{
				`{"type":"system","subtype":"api_retry","attempt":1,"max_retries":10,"retry_delay_ms":500,"error_status":429,"error":"rate_limit","session_id":"s1"}`,
				begun, done, counted, ended,
			},
			want: engine.Reply{Message: engine.Message(false, "", "done"), Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}, Session: "s1"},
		},
		{name: "cut_off", script: []string{`{"type":"result","result":"do","stop_reason":"max_tokens","session_id":"s1"}`}, err: engine.ErrCutOff},
		{name: "usage_limit", script: []string{`{"type":"assistant","error":"rate_limit","message":{"content":[]}}`, `{"type":"result","is_error":true}`}, err: errLimit},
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

// recorded returns the lines the Claude Code CLI wrote in the recording named name under testdata: what the CLI of the
// version its first line names wrote to its output when it was run as the adapter runs it.
func recorded(t *testing.T, name string) []string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name+".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	var runtime struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &runtime); err != nil || runtime.Version == "" {
		t.Fatalf("the first line of the recording %s names the runtime's version %q, %v", name, runtime.Version, err)
	}
	return lines[1:]
}

// Pipeline: A recorded session the Claude CLI does not have is replaced by a new one.
func TestASessionTheCLIDoesNotHaveIsReplacedByANewOne(t *testing.T) {
	t.Parallel()
	e, commands := scripted(t, enginetest.Kept("token"), recorded(t, "lost"), recorded(t, "answer"))
	req := hello
	req.Session = "lost"

	reply, err := e.Step(t.Context(), req)

	if err != nil || reply.Session != answeredSession || len(*commands) != 2 ||
		!slices.Contains((*commands)[0].args, "--resume") || !slices.Contains((*commands)[1].args, "--session-id") {
		t.Errorf("Step(req) of a lost session = %+v, %v after the starts %q; want the answer of the session %s, of a resumed then a new session", reply, err, *commands, answeredSession)
	}
}

// Pipeline: The recorded stream of a Claude CLI that has no credential it accepts signs the engine out.
// The recording is of a CLI given no token: it is where the CLI names authentication_failed without a sign-in to record with.
func TestATokenTheCLIRefusesIsRemovedAndTheEngineSignedOut(t *testing.T) {
	t.Parallel()
	credentials := enginetest.Kept("token")
	e, commands := scripted(t, credentials, recorded(t, "no-credential"))

	_, err := e.Step(t.Context(), hello)

	_, kept, loadErr := credentials.Load(t.Context())
	if !errors.Is(err, engine.ErrSignedOut) || kept || loadErr != nil || len(*commands) != 1 || !slices.Contains((*commands)[0].env, "CLAUDE_CODE_OAUTH_TOKEN=token") {
		t.Errorf("Step(hello) = %v, the token kept %v, %v, after the starts %q; want %v, the token removed and one start with it", err, kept, loadErr, *commands, engine.ErrSignedOut)
	}
}

// Pipeline: A line of the Claude CLI that is not JSON fails the step with the line.
func TestALineOfTheCLIThatIsNotJSONFailsTheStepWithTheLine(t *testing.T) {
	t.Parallel()
	e, _ := scripted(t, enginetest.Kept("token"), []string{begun, "Killed"})
	want := `the Claude CLI wrote "Killed\n": `
	if reply, err := e.Step(t.Context(), hello); err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Step(hello) = %+v, %v; want an error that begins with %q", reply, err, want)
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
	e, _ := scripted(t, enginetest.Kept("token"), append(lines, begun, counted, ended))
	var got []dialog.Message
	req := hello
	req.Watch = func(m dialog.Message) { got = append(got, m) }
	if _, err := e.Step(t.Context(), req); err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	return got
}

// Pipeline: The Claude stream lines become reports.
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

// Pipeline: A new thought after text shows the thinking again.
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

// Pipeline: The tools of a step reach the runtime of a test through Step.
// Pipeline: Claude CLI arguments allow only Duq's loopback MCP server when tools are present.
// Pipeline: The MCP configuration is a file only its owner reads.
func TestAStepOffersDuqsToolsToTheCLIInAConfigurationOfItsOwnerOnly(t *testing.T) {
	t.Parallel()
	e, starts := playing(t, enginetest.Script{Calls: []enginetest.Call{
		{Tools: []enginetest.ToolCall{{Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)}}, Usage: dialog.Usage{InputTokens: 5, OutputTokens: 1}},
		{Text: "done", Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}},
	}})
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "body of " + string(args)}, nil
	})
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
	raw, err := fs.ReadFile(os.DirFS(filepath.Join(e.Config.Place.Dir, "claude")), "mcp.json")
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", path, err)
	}
	var mcpCfg struct {
		McpServers map[string]struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &mcpCfg); err != nil || mcpCfg.McpServers["duq"].URL == "" || !strings.HasPrefix(mcpCfg.McpServers["duq"].Headers["Authorization"], "Bearer ") {
		t.Errorf("mcp.json = %s (%v); want server duq with url and Authorization", raw, err)
	}
	parts := reply.Message.Parts
	if info.Mode().Perm() != 0o600 || len(*starts) != 2 || len((*starts)[0]) < 4 ||
		!slices.Contains((*starts)[0], "--strict-mcp-config") ||
		!slices.Contains((*starts)[0], "--tools") ||
		!slices.Equal((*starts)[0][len((*starts)[0])-4:], []string{"--mcp-config", path, "--allowedTools", "mcp__duq__*"}) ||
		slices.Contains((*starts)[1], "--mcp-config") || !slices.Contains((*starts)[0], "--replay-user-messages") {
		t.Errorf("Step wrote the configuration of mode %o and started the CLI with %q; want mode 600, the messages written back, strict MCP config and tools only", info.Mode().Perm(), *starts)
	}
	if len(parts) != 3 || parts[0].Name != "read_note" || parts[1].Content != `body of {"path":"a.md"}` || len(provider.Calls()) != 1 {
		t.Errorf("Step(req) with tools returned the parts %+v and called the provider %d times; want the call of read_note, its response, the text and one call", parts, len(provider.Calls()))
	}
}

// Pipeline: The Claude CLI is asked for its thinking.
func TestPipelineTheClaudeCLIIsAskedForItsThinking(t *testing.T) {
	t.Parallel()
	e, commands := scripted(t, enginetest.Kept("token"), []string{begun, done, counted, ended})
	if _, err := e.Step(t.Context(), hello); err != nil {
		t.Fatalf("Step(hello) = %v; want nil", err)
	}
	if len(*commands) != 1 {
		t.Fatalf("Step started %d processes; want 1", len(*commands))
	}
	args := (*commands)[0].args
	i := slices.Index(args, "--thinking-display")
	if !slices.Contains(args, "--include-partial-messages") || i < 0 || i+1 >= len(args) || args[i+1] != "summarized" {
		t.Errorf("Step started the CLI with %q; want --include-partial-messages and --thinking-display summarized", args)
	}
}

// Pipeline: Claude uses distinct MCP config files per slot.
// Pipeline: Non-default slot writes mcp-cheap.json.
func TestSlotIsolatesMCPConfigPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	creds := enginetest.Kept("token")
	type slotRun struct {
		slot     string
		wantFile string
		args     []string
		err      error
	}
	runs := []*slotRun{
		{slot: "", wantFile: "mcp.json"},
		{slot: "cheap", wantFile: "mcp-cheap.json"},
	}
	var wg sync.WaitGroup
	for _, r := range runs {
		wg.Add(1)
		go func(r *slotRun) {
			defer wg.Done()
			e := newEngine(adapter.Config{
				Model: "model", Slot: r.slot, Timeout: time.Minute, Log: slog.New(slog.DiscardHandler),
				Credentials: creds, Place: adapter.Place{Command: "/runtime/claude", Dir: dir},
			}, (&processtest.Bridge{}).Listen)
			e.Start = processtest.Spawn(func(args, _ []string) *process.Process {
				r.args = args
				proc, out := processtest.Awaiting(e.Config.Log, io.Discard)
				go func() {
					writeLines(out, []string{begun, counted, ended})
					if err := out.Close(); err != nil {
						t.Errorf("Close: %v", err)
					}
				}()
				return proc
			})
			t.Cleanup(func() {
				if err := e.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			})
			provider := toolstest.New()
			provider.Add(tools.Tool{Name: "read_note"}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "ok"}, nil
			})
			_, r.err = e.Step(t.Context(), engine.Request{System: "system", Messages: hello.Messages, Tools: provider})
		}(r)
	}
	wg.Wait()
	for _, r := range runs {
		if r.err != nil {
			t.Fatalf("slot %q Step = %v; want nil", r.slot, r.err)
		}
		wantPath := filepath.Join(dir, "claude", r.wantFile)
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("slot %q Stat(%q): %v", r.slot, wantPath, err)
		}
		idx := slices.Index(r.args, "--mcp-config")
		if idx < 0 || idx+1 >= len(r.args) || r.args[idx+1] != wantPath {
			t.Errorf("slot %q args = %q; want --mcp-config %q", r.slot, r.args, wantPath)
		}
	}
}
