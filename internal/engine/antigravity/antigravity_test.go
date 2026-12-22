package antigravity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// acpAgent is the runtime of a test: it answers the adapter in ACP as its fields say and records what it was asked. A
// method of acp.Agent it does not define is not called.
type acpAgent struct {
	acp.Agent
	conn *acp.AgentSideConnection
	out  io.Closer
	// opened and loaded are the errors of a new and of a loaded session.
	opened, loaded error
	// updates are sent during a prompt, then permission is asked for the tool named asked, when there is one.
	updates  []acp.SessionUpdate
	asked    string
	response acp.PromptResponse
	// input is the raw input of the tool asked; when the adapter allows it, the runtime calls read_note through the
	// server its agent file names.
	input string
	// exits makes the runtime exit during a prompt.
	exits bool
	// bridge is the test's listener of the adapter's bridge, and dir the runtime's directory.
	bridge *processtest.Bridge
	dir    string

	mu      sync.Mutex
	prompts [][]acp.ContentBlock
	// metas are the _meta of the sessions opened, and servers the MCP servers of every session request, loaded or new.
	metas   []acp.Meta
	servers [][]acp.McpServer
}

func (a *acpAgent) Initialize(context.Context, acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{ProtocolVersion: acp.ProtocolVersionNumber, AuthMethods: []acp.AuthMethod{}}, nil
}

func (a *acpAgent) NewSession(_ context.Context, req acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	a.mu.Lock()
	a.metas = append(a.metas, req.Meta)
	a.servers = append(a.servers, req.McpServers)
	a.mu.Unlock()
	return acp.NewSessionResponse{SessionId: "s1"}, a.opened
}

func (a *acpAgent) LoadSession(_ context.Context, req acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	a.mu.Lock()
	a.servers = append(a.servers, req.McpServers)
	a.mu.Unlock()
	return acp.LoadSessionResponse{}, a.loaded
}

func (a *acpAgent) SetSessionConfigOption(context.Context, acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	return acp.SetSessionConfigOptionResponse{}, nil
}

func (a *acpAgent) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	a.mu.Lock()
	a.prompts = append(a.prompts, req.Prompt)
	a.mu.Unlock()
	if a.exits {
		return acp.PromptResponse{}, a.out.Close()
	}
	for _, u := range a.updates {
		if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: u}); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	if a.asked != "" {
		update := acp.ToolCallUpdate{ToolCallId: "t1", Name: acp.PatchSet(a.asked)}
		if a.input != "" {
			update.RawInput = acp.PatchSet(json.RawMessage(a.input))
		}
		resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
			SessionId: req.SessionId,
			ToolCall:  update,
			Options: []acp.PermissionOption{
				{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
				{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
			},
		})
		if err != nil {
			return acp.PromptResponse{}, err
		}
		if resp.Outcome.Selected != nil && resp.Outcome.Selected.OptionId == "allow" {
			if err := a.call(ctx); err != nil {
				return acp.PromptResponse{}, err
			}
		}
	}
	return a.response, nil
}

// agentFile returns the agent file the adapter wrote for the runtime.
func (a *acpAgent) agentFile() (string, error) {
	data, err := os.ReadFile(filepath.Join(a.dir, ".gemini", "config", "agents", "duq.md"))
	return string(data), err
}

// server returns Duq's server as the agent file names it: its address and the value of its Authorization header, each
// a JSON string.
func (a *acpAgent) server() (url, authorization string, err error) {
	file, err := a.agentFile()
	if err != nil {
		return "", "", err
	}
	for line := range strings.Lines(file) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "url: "); ok {
			err = errors.Join(err, json.Unmarshal([]byte(value), &url))
		}
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "Authorization: "); ok {
			err = errors.Join(err, json.Unmarshal([]byte(value), &authorization))
		}
	}
	return url, authorization, err
}

// call calls read_note with the path a.md through Duq's server as the agent file names it.
func (a *acpAgent) call(ctx context.Context) error {
	url, authorization, err := a.server()
	if err != nil {
		return err
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "runtime"}, nil).Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: url, HTTPClient: a.bridge.Client(authorization), DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		return err
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": "a.md"}})
	return errors.Join(err, session.Close())
}

// served returns an engine whose every start of the runtime connects it to a; it reports the number of starts.
func served(t *testing.T, a *acpAgent) (*Engine, *int) {
	t.Helper()
	return logged(t, a, slog.New(slog.DiscardHandler))
}

// logged returns an engine that logs to log and whose every start of the runtime connects it to a; it reports the
// number of starts.
func logged(t *testing.T, a *acpAgent, log *slog.Logger) (*Engine, *int) {
	t.Helper()
	a.bridge, a.dir = &processtest.Bridge{}, t.TempDir()
	e := newEngine(adapter.Config{Model: "model", Timeout: time.Minute, Log: log, Place: adapter.Place{Command: "/runtime/agy", Dir: a.dir}}, a.bridge.Listen)
	starts := 0
	e.Start = processtest.Spawn(func([]string, []string) *process.Process {
		starts++
		input, toAgent := io.Pipe()
		proc, out := processtest.Awaiting(log, toAgent)
		a.out = out
		a.conn = acp.NewAgentSideConnection(a, out, input)
		t.Cleanup(func() {
			if err := toAgent.Close(); err != nil {
				t.Errorf("closing the runtime's input: %v", err)
			}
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

// notes returns a provider of the tool read_note of the description, which answers with its arguments.
func notes(description string) *toolstest.Memory {
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note", Description: description}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "body of " + string(args)}, nil
	})
	return provider
}

// promptUsage is what the runtime reports of a prompt.
var promptUsage = &acp.Usage{InputTokens: 1200, OutputTokens: 50, CachedReadTokens: acp.Ptr[int64](1000)}

// conversation is a request whose last message follows an answer.
var conversation = engine.Request{System: "System text.", Messages: []dialog.Message{
	dialog.TextMessage(dialog.User, "hi"), dialog.TextMessage(dialog.Assistant, "hello"), dialog.TextMessage(dialog.User, "next"),
}}

func TestTheInputOfACallHoldsWhatTheRuntimeReadAndWroteOfItsCache(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		reported acp.Usage
		want     dialog.Usage
	}{
		{
			name:     "read_and_written",
			reported: acp.Usage{InputTokens: 1200, OutputTokens: 50, CachedReadTokens: acp.Ptr[int64](1000), CachedWriteTokens: acp.Ptr[int64](100)},
			want:     dialog.Usage{InputTokens: 2300, OutputTokens: 50, CacheReadInputTokens: 1000},
		},
		{
			name:     "read",
			reported: acp.Usage{InputTokens: 2146, OutputTokens: 7, CachedReadTokens: acp.Ptr[int64](12924)},
			want:     dialog.Usage{InputTokens: 15070, OutputTokens: 7, CacheReadInputTokens: 12924},
		},
		{
			name:     "no_cache",
			reported: acp.Usage{InputTokens: 7, OutputTokens: 3},
			want:     dialog.Usage{InputTokens: 7, OutputTokens: 3},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := usage(&c.reported); got != c.want {
				t.Fatalf("usage = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAStepIsTheAnswerOfThePromptOrTheFailureItNames(t *testing.T) {
	t.Parallel()
	answered := acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}
	sessionErr := acp.NewRequestError(-32603, "the runtime failed", "details")
	for _, c := range []struct {
		name  string
		agent *acpAgent
		want  engine.Reply
		// err is the error the step names; text, the start of the text of an error it does not name.
		err  error
		text string
	}{
		{
			name: "answer", agent: &acpAgent{updates: []acp.SessionUpdate{acp.UpdateAgentThoughtText("Plan"), acp.UpdateAgentMessageText("Hello")}, response: answered},
			want: engine.Reply{Message: engine.Message(true, "Plan", "Hello"), Usage: dialog.Usage{InputTokens: 2200, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"},
		},
		{
			name:  "no_usage",
			agent: &acpAgent{updates: []acp.SessionUpdate{acp.UpdateAgentMessageText("\n⚠ quota exceeded\n")}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn}},
			text:  "the Antigravity CLI failed: ⚠ quota exceeded",
		},
		{
			name: "no_text_the_application_decides_on", agent: &acpAgent{response: answered},
			want: engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 2200, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"},
		},
		{name: "cut_off", agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonMaxTokens}}, err: engine.ErrCutOff},
		{name: "refused", agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonRefusal}}, err: engine.ErrRefused},
		{name: "built_in_tool", agent: &acpAgent{asked: "run_command", response: answered}, err: engine.ErrToolRejected},
		{name: "failed_session", agent: &acpAgent{opened: sessionErr}, text: "the runtime failed: \"details\""},
		{name: "exit", agent: &acpAgent{exits: true}, text: "the engine exited: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, _ := served(t, c.agent)
			reply, err := e.Step(t.Context(), conversation)
			var matched bool
			switch {
			case c.err != nil:
				matched = errors.Is(err, c.err)
			case c.text != "":
				matched = err != nil && strings.HasPrefix(err.Error(), c.text)
			default:
				matched = err == nil
			}
			if !matched || !reflect.DeepEqual(reply, c.want) {
				t.Errorf("Step(conversation) = %+v, %v; want %+v, an error %v or starting with %q", reply, err, c.want, c.err, c.text)
			}
		})
	}
}

func TestASignedOutRuntimeIsStoppedAndTheStepSignedOut(t *testing.T) {
	t.Parallel()
	e, starts := served(t, &acpAgent{opened: acp.NewRequestError(-32000, "Authentication required", nil)})
	for range 2 {
		if _, err := e.Step(t.Context(), conversation); !errors.Is(err, engine.ErrSignedOut) {
			t.Errorf("Step(conversation) = %v; want %v", err, engine.ErrSignedOut)
		}
	}
	if *starts != 2 {
		t.Errorf("Step started the runtime %d times; want 2, once for each step", *starts)
	}
}

func TestASessionIsGivenTheContextItDoesNotHold(t *testing.T) {
	t.Parallel()
	a := &acpAgent{
		loaded: acp.NewRequestError(sessionNotFound, "Session not found", nil), response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage},
		updates: []acp.SessionUpdate{acp.UpdateAgentMessageText("Hello")},
	}
	e, _ := served(t, a)
	lost := conversation
	lost.Session = "lost"
	first, firstErr := e.Step(t.Context(), lost)
	kept := conversation
	kept.Session = first.Session
	_, keptErr := e.Step(t.Context(), kept)

	history := acp.TextBlock("<conversation_history>\n<message role=\"user\">hi</message>\n<message role=\"assistant\">hello</message>\n</conversation_history>")
	want := [][]acp.ContentBlock{{history, acp.TextBlock("next")}, {acp.TextBlock("next")}}
	if err := errors.Join(firstErr, keptErr); err != nil || !reflect.DeepEqual(a.prompts, want) {
		t.Errorf("Step of a lost session, then of the kept one, prompted the runtime with %+v, %v; want %+v, nil", a.prompts, err, want)
	}
}

func TestTheRuntimesChunksBecomeReports(t *testing.T) {
	t.Parallel()
	e, _ := served(t, &acpAgent{
		updates:  []acp.SessionUpdate{acp.UpdateAgentThoughtText("Plan"), acp.UpdateAgentMessageText("Hel"), acp.UpdateAgentMessageText("lo")},
		response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage},
	})
	var got []dialog.Message
	req := conversation
	req.Watch = func(m dialog.Message) { got = append(got, m) }
	if _, err := e.Step(t.Context(), req); err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	plan := dialog.Part{Type: dialog.Reasoning, Content: "Plan"}
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{plan}},
		{Role: dialog.Assistant, Parts: []dialog.Part{plan, {Type: dialog.Text, Content: "Hel"}}},
		{Role: dialog.Assistant, Parts: []dialog.Part{plan, {Type: dialog.Text, Content: "Hello"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step reported the chunks as %v; want %v", got, want)
	}
}

func TestTheAntigravityAdapterStartsTheRuntimeAgainForOtherTools(t *testing.T) {
	t.Parallel()
	e, starts := served(t, &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}})
	for i, description := range []string{"Reads a note", "Reads a note", "Reads a note otherwise"} {
		req := conversation
		req.Tools = notes(description)
		if _, err := e.Step(t.Context(), req); err != nil {
			t.Fatalf("Step(req) with %q = %v; want nil", description, err)
		}
		if want := []int{1, 1, 2}[i]; *starts != want {
			t.Errorf("after Step with %q the runtime was started %d times; want %d", description, *starts, want)
		}
	}
}

// Pipeline: The tools of a step reach the runtime of a test through Step.
func TestTheRuntimeIsAllowedOnlyTheOfferedToolsOfDuq(t *testing.T) {
	t.Parallel()
	answered := acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}
	for _, tc := range []struct {
		name, tool, input string
		offered           bool
		want              error
	}{
		{name: "tool_of_duq_offered", tool: "call_mcp_tool", input: `{"ServerName":"duq","ToolName":"read_note"}`, offered: true},
		{name: "tool_of_another_server", tool: "call_mcp_tool", input: `{"ServerName":"other","ToolName":"read_note"}`, offered: true, want: engine.ErrToolRejected},
		{name: "tool_of_duq_not_offered", tool: "call_mcp_tool", input: `{"ServerName":"duq","ToolName":"delete_note"}`, offered: true, want: engine.ErrToolRejected},
		{name: "built_in_tool_when_tools_offered", tool: "read_file", offered: true, want: engine.ErrToolRejected},
		{name: "tool_of_duq_when_none_offered", tool: "call_mcp_tool", input: `{"ServerName":"duq","ToolName":"read_note"}`, want: engine.ErrToolRejected},
		{name: "double_underscore_prefix_offered", tool: "mcp__duq__read_note", offered: true},
		{name: "single_underscore_prefix_offered", tool: "mcp_duq_read_note", offered: true},
		{name: "slash_prefix_offered", tool: "duq/read_note", offered: true},
		{name: "double_underscore_prefix_not_offered", tool: "mcp__duq__delete_note", offered: true, want: engine.ErrToolRejected},
		{name: "single_underscore_prefix_not_offered", tool: "mcp_duq_delete_note", offered: true, want: engine.ErrToolRejected},
		{name: "slash_prefix_not_offered", tool: "duq/delete_note", offered: true, want: engine.ErrToolRejected},
		{name: "prefix_of_another_server", tool: "mcp__other__read_note", offered: true, want: engine.ErrToolRejected},
		{name: "prefix_when_none_offered", tool: "mcp__duq__read_note", want: engine.ErrToolRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, _ := served(t, &acpAgent{asked: tc.tool, input: tc.input, response: answered})
			provider := notes("Reads a note")
			req := conversation
			if tc.offered {
				req.Tools = provider
			}
			reply, err := e.Step(t.Context(), req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Step(req) = %v; want %v", err, tc.want)
			}
			if parts := reply.Message.Parts; tc.want == nil && (len(parts) != 2 || parts[1].Content != `body of {"path":"a.md"}` || len(provider.Calls()) != 1) {
				t.Errorf("Step(req) returned the parts %+v and called the provider %d times; want the call of read_note, its response and one call", parts, len(provider.Calls()))
			}
		})
	}
}

func TestARejectedToolIsLoggedByItsNameOnly(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelWarn}))
	e, _ := logged(t, &acpAgent{asked: "mcp__other__read_note", input: `{"path":"a.md"}`, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}, log)
	req := conversation
	req.Tools = notes("Reads a note")
	if _, err := e.Step(t.Context(), req); !errors.Is(err, engine.ErrToolRejected) {
		t.Errorf("Step(req) = %v; want %v", err, engine.ErrToolRejected)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("the log %q is not one JSON record: %v", out.String(), err)
	}
	delete(got, slog.TimeKey)
	if want := map[string]any{"level": "WARN", "msg": "tool rejected", "tool": "mcp__other__read_note"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the runtime asked for a tool Duq did not offer the log was %v; want %v", got, want)
	}
}

func TestTheRuntimeIsGivenDuqsServerAndItsToolsWholeOnlyWhenToolsAreOffered(t *testing.T) {
	t.Parallel()
	a := &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
	e, _ := served(t, a)
	files := make([]string, 0, 2)
	for _, provider := range []tools.Provider{notes("Reads a note"), nil} {
		req := conversation
		req.Tools = provider
		if _, err := e.Step(t.Context(), req); err != nil {
			t.Fatalf("Step(req) = %v; want nil", err)
		}
		file, err := a.agentFile()
		if err != nil {
			t.Fatalf("reading the agent file: %v", err)
		}
		files = append(files, file)
	}
	with, without := files[0], files[1]
	if !strings.Contains(with, `url: "http://bridge.test/mcp"`) || !strings.Contains(with, `Authorization: "Bearer `) ||
		!strings.Contains(without, "mcpServers: []") || strings.Contains(without, "url:") {
		t.Errorf("Step wrote the agent file\n%s\nwith tools and\n%s\nwithout; want Duq's server and its authorization with tools and no server without", with, without)
	}
	want := acp.Meta{"antigravity": json.RawMessage(`{"eagerMcpServers":["duq"]}`)}
	if len(a.metas) != 2 || !reflect.DeepEqual(a.metas[0], want) || len(a.metas[1]) != 0 {
		t.Errorf("Step opened the sessions with the _meta %v; want %v with tools and none without", a.metas, want)
	}
}

// Pipeline: A session request names Duq's MCP server only when tools are offered.
func TestASessionRequestNamesDuqsServerOnlyWhenToolsAreOffered(t *testing.T) {
	t.Parallel()
	a := &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
	e, _ := served(t, a)
	want := make([][]acp.McpServer, 0, 3)
	for _, step := range []struct {
		session string
		tools   tools.Provider
	}{{"kept", notes("Reads a note")}, {"", notes("Reads a note")}, {"", nil}} {
		req := conversation
		req.Session, req.Tools = step.session, step.tools
		if _, err := e.Step(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		servers := []acp.McpServer{}
		if step.tools != nil {
			_, authorization, err := a.server()
			if err != nil || !strings.HasPrefix(authorization, "Bearer ") {
				t.Fatalf("the agent file names the authorization %q, %v", authorization, err)
			}
			servers = []acp.McpServer{{Http: &acp.McpServerHttpInline{
				Name: "duq", Type: "http", Url: "http://bridge.test/mcp", Headers: []acp.HttpHeader{{Name: "Authorization", Value: authorization}},
			}}}
		}
		want = append(want, servers)
	}
	if !reflect.DeepEqual(a.servers, want) {
		t.Fatalf("the session requests named the MCP servers %+v; want %+v", a.servers, want)
	}
}
