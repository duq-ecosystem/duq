package claude

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
)

// result is a result line of a call that ended well.
const result = `{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`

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
	})
	var commands []started
	e.spawn = processtest.Spawn(func(args, env []string) *process.Process {
		proc, out := processtest.Awaiting(e.cfg.Log, io.Discard)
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
		{"an answer with the streamed reasoning", []string{
			`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Count"}}}`, result,
		}, engine.Reply{Message: engine.Message(true, "Count", "done"), Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}, Session: "s1"}, nil},
		{"the cache reads in the input", []string{`{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1","usage":` +
			`{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":50}}`,
		}, engine.Reply{Message: engine.Message(false, "", "done"), Usage: dialog.Usage{InputTokens: 1120, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"}, nil},
		{"no text, which the application decides on", []string{`{"type":"result","result":"","stop_reason":"end_turn","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2}}`},
			engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 5, OutputTokens: 2}, Session: "s1"}, nil},
		{"no usage", []string{`{"type":"result","result":"done","stop_reason":"end_turn","session_id":"s1"}`}, engine.Reply{}, engine.ErrNoUsage},
		{"cut off", []string{`{"type":"result","result":"do","stop_reason":"max_tokens","session_id":"s1"}`}, engine.Reply{}, engine.ErrCutOff},
		{"the usage limit", []string{`{"type":"assistant","error":"rate_limit","message":{"content":[]}}`, `{"type":"result","is_error":true}`}, engine.Reply{}, errLimit},
		{"a tool when none is offered", []string{`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__duq__read_note"}]}}`, result}, engine.Reply{}, engine.ErrToolRejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, _ := scripted(t, enginetest.Kept("token"), c.script)
			reply, err := e.Step(t.Context(), hello)
			if !errors.Is(err, c.err) || !reflect.DeepEqual(reply, c.want) {
				t.Fatalf("Step returned %+v, %v; want %+v, %v", reply, err, c.want, c.err)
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
		t.Fatalf("Step returned %+v, %v after the starts %q; want the answer of a resumed then a new session", reply, err, *commands)
	}
}

func TestATokenTheCLIRefusesIsRemovedAndTheEngineSignedOut(t *testing.T) {
	t.Parallel()
	credentials := enginetest.Kept("token")
	e, commands := scripted(t, credentials,
		[]string{`{"type":"assistant","error":"authentication_failed","message":{"content":[]}}`, `{"type":"result","is_error":true}`})

	_, err := e.Step(t.Context(), hello)

	_, kept, loadErr := credentials.Load(t.Context())
	if !errors.Is(err, engine.ErrSignedOut) || kept || loadErr != nil || !slices.Contains((*commands)[0].env, "CLAUDE_CODE_OAUTH_TOKEN=token") {
		t.Fatalf("Step returned %v and the token is kept %v, %v; want %v and the token removed", err, kept, loadErr, engine.ErrSignedOut)
	}
}

func TestAStepWithoutAKeptTokenIsSignedOutAndStartsNothing(t *testing.T) {
	t.Parallel()
	e, commands := scripted(t, &enginetest.Credentials{})
	if _, err := e.Step(t.Context(), hello); !errors.Is(err, engine.ErrSignedOut) || len(*commands) != 0 {
		t.Fatalf("Step returned %v and started %d processes, want %v and none", err, len(*commands), engine.ErrSignedOut)
	}
}

// reports returns the messages a step whose CLI writes the lines and a result reports to its watch.
func reports(t *testing.T, lines ...string) []dialog.Message {
	t.Helper()
	e, _ := scripted(t, enginetest.Kept("token"), append(lines, result))
	var got []dialog.Message
	req := hello
	req.Watch = func(m dialog.Message) { got = append(got, m) }
	if _, err := e.Step(t.Context(), req); err != nil {
		t.Fatal(err)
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

// TestTheCLIMayUseOnlyDuqsToolsWhenTheyAreOffered calls a process that offers tools directly: a step offers them
// only through the bridge's listener, which a unit test does not open.
func TestTheCLIMayUseOnlyDuqsToolsWhenTheyAreOffered(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool string
		want error
	}{
		{tool: "mcp__duq__read_note"},
		{tool: "Bash", want: engine.ErrToolRejected},
	} {
		e, _ := scripted(t, enginetest.Kept("token"))
		proc, out := processtest.Awaiting(e.cfg.Log, io.Discard)
		go writeLines(out, []string{`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"` + tc.tool + `"}]}}`, result})
		p := &cli{run: run{tools: true}, proc: proc, out: bufio.NewReader(proc.Stdout)}
		if _, err := e.call(t.Context(), p, []string{"hi"}, nil); !errors.Is(err, tc.want) {
			t.Errorf("a use of %s with tools offered ended with %v, want %v", tc.tool, err, tc.want)
		}
		if err := proc.Stop(); err != nil {
			t.Error(err)
		}
	}
}
