package antigravity

import (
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
	log := slog.New(slog.DiscardHandler)
	a.bridge, a.dir = &processtest.Bridge{}, t.TempDir()
	e := newEngine(adapter.Config{Model: "model", Timeout: time.Minute, Log: log, Place: adapter.Place{Command: "/runtime/agy", Dir: a.dir}}, a.bridge.Listen)
	starts := 0
	e.spawn = processtest.Spawn(func([]string, []string) *process.Process {
		starts++
		input, toAgent := io.Pipe()
		proc, out := processtest.Awaiting(log, toAgent)
		a.out = out
		a.conn = acp.NewAgentSideConnection(a, out, input)
		t.Cleanup(func() {
			if err := toAgent.Close(); err != nil {
				t.Error(err)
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

func TestAStepIsTheAnswerOfThePromptOrTheFailureItNames(t *testing.T) {
	t.Parallel()
	answered := acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}
	sessionErr := acp.NewRequestError(-32603, "the runtime failed", "details")
	for _, c := range []struct {
		name  string
		agent *acpAgent
		want  engine.Reply
		err   string
	}{
		{"an answer", &acpAgent{updates: []acp.SessionUpdate{acp.UpdateAgentThoughtText("Plan"), acp.UpdateAgentMessageText("Hello")}, response: answered},
			engine.Reply{Message: engine.Message(true, "Plan", "Hello"), Usage: dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"}, ""},
		{"no usage", &acpAgent{updates: []acp.SessionUpdate{acp.UpdateAgentMessageText("\n⚠ quota exceeded\n")}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn}},
			engine.Reply{}, "the Antigravity CLI failed: ⚠ quota exceeded"},
		{"no text, which the application decides on", &acpAgent{response: answered},
			engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"}, ""},
		{"cut off", &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonMaxTokens}}, engine.Reply{}, engine.ErrCutOff.Error()},
		{"refused", &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonRefusal}}, engine.Reply{}, engine.ErrRefused.Error()},
		{"a built-in tool", &acpAgent{asked: "run_command", response: answered}, engine.Reply{}, engine.ErrToolRejected.Error()},
		{"a failed session", &acpAgent{opened: sessionErr}, engine.Reply{}, "the runtime failed: \"details\""},
		{"an exit", &acpAgent{exits: true}, engine.Reply{}, "the engine exited: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, _ := served(t, c.agent)
			reply, err := e.Step(t.Context(), conversation)
			if (err == nil) != (c.err == "") || err != nil && !strings.HasPrefix(err.Error(), c.err) || !reflect.DeepEqual(reply, c.want) {
				t.Fatalf("Step returned %+v, %v; want %+v, %q", reply, err, c.want, c.err)
			}
		})
	}
}

func TestASignedOutRuntimeIsStoppedAndTheStepSignedOut(t *testing.T) {
	t.Parallel()
	e, starts := served(t, &acpAgent{opened: acp.NewRequestError(-32000, "Authentication required", nil)})
	for range 2 {
		if _, err := e.Step(t.Context(), conversation); !errors.Is(err, engine.ErrSignedOut) {
			t.Fatalf("Step returned %v, want %v", err, engine.ErrSignedOut)
		}
	}
	if *starts != 2 {
		t.Fatalf("the runtime was started %d times, want once for each step", *starts)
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
		t.Fatalf("the runtime was prompted with %+v, %v; want %+v", a.prompts, err, want)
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
		t.Fatal(err)
	}
	plan := dialog.Part{Type: dialog.Reasoning, Content: "Plan"}
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{plan}},
		{Role: dialog.Assistant, Parts: []dialog.Part{plan, {Type: dialog.Text, Content: "Hel"}}},
		{Role: dialog.Assistant, Parts: []dialog.Part{plan, {Type: dialog.Text, Content: "Hello"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the chunks were reported as %v, want %v", got, want)
	}
}

func TestTheAntigravityAdapterStartsTheRuntimeAgainForOtherTools(t *testing.T) {
	t.Parallel()
	e, starts := served(t, &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}})
	for i, description := range []string{"Reads a note", "Reads a note", "Reads a note otherwise"} {
		req := conversation
		req.Tools = notes(description)
		if _, err := e.Step(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if want := []int{1, 1, 2}[i]; *starts != want {
			t.Fatalf("after the step with %q the runtime was started %d times, want %d", description, *starts, want)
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
		{name: "a tool of Duq offered", tool: "call_mcp_tool", input: `{"ServerName":"duq","ToolName":"read_note"}`, offered: true},
		{name: "a tool of another server", tool: "call_mcp_tool", input: `{"ServerName":"other","ToolName":"read_note"}`, offered: true, want: engine.ErrToolRejected},
		{name: "a tool of Duq not offered", tool: "call_mcp_tool", input: `{"ServerName":"duq","ToolName":"delete_note"}`, offered: true, want: engine.ErrToolRejected},
		{name: "a built-in tool when tools are offered", tool: "read_file", offered: true, want: engine.ErrToolRejected},
		{name: "a tool of Duq when none is offered", tool: "call_mcp_tool", input: `{"ServerName":"duq","ToolName":"read_note"}`, want: engine.ErrToolRejected},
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
				t.Fatalf("Step returned %v, want %v", err, tc.want)
			}
			if parts := reply.Message.Parts; tc.want == nil && (len(parts) != 2 || parts[1].Content != `body of {"path":"a.md"}` || len(provider.Calls()) != 1) {
				t.Fatalf("the step returned the parts %+v; want the call of read_note and its response", parts)
			}
		})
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
			t.Fatal(err)
		}
		file, err := a.agentFile()
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	with, without := files[0], files[1]
	if !strings.Contains(with, `url: "http://bridge.test/mcp"`) || !strings.Contains(with, `Authorization: "Bearer `) ||
		!strings.Contains(without, "mcpServers: []") || strings.Contains(without, "url:") {
		t.Fatalf("the agent file is\n%s\nwith tools and\n%s\nwithout", with, without)
	}
	want := acp.Meta{"antigravity": json.RawMessage(`{"eagerMcpServers":["duq"]}`)}
	if len(a.metas) != 2 || !reflect.DeepEqual(a.metas[0], want) || len(a.metas[1]) != 0 {
		t.Fatalf("the sessions were opened with the _meta %v, want %v with tools and none without", a.metas, want)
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
		t.Fatalf("the session requests named the MCP servers %+v, want %+v", a.servers, want)
	}
}
