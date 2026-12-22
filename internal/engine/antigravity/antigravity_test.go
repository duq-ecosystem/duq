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

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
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
	// updates are sent during a prompt, then permission is asked for each tool named in asked; a tool allowed is called
	// as read_note with the path a.md through the server of the session request.
	updates  []acp.SessionUpdate
	asked    []string
	response acp.PromptResponse
	// exits makes the runtime exit during a prompt.
	exits bool
	// script, when it is set, is what the model does in every prompt, in place of the fields above.
	script *enginetest.Script
	// bridge is the test's listener of the adapter's bridge, and dir the runtime's directory.
	bridge *processtest.Bridge
	dir    string

	mu      sync.Mutex
	prompts [][]acp.ContentBlock
	// metas are the _meta of the sessions opened, and servers the MCP servers of every session request, loaded or new.
	metas   []acp.Meta
	servers [][]acp.McpServer
	// answers are the options the adapter selected for the permission requests, in order.
	answers []string
}

// Cancel is the adapter's word that the prompt of the session has ended on its side.
func (*acpAgent) Cancel(context.Context, acp.CancelNotification) error { return nil }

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
	if a.script != nil {
		return a.play(ctx, req.SessionId)
	}
	for _, u := range a.updates {
		if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: u}); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	for _, name := range a.asked {
		allowed, err := a.ask(ctx, req.SessionId, name)
		if err == nil && allowed {
			err = a.callTool(ctx, "read_note", json.RawMessage(`{"path":"a.md"}`))
		}
		if err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return a.response, nil
}

// agentFile returns the agent file the adapter wrote for the runtime.
func (a *acpAgent) agentFile() (string, error) {
	data, err := os.ReadFile(filepath.Join(a.dir, ".gemini", "config", "agents", "duq.md"))
	return string(data), err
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
		// err is the error the step names; text, the start of the text of an error it does not name, or the whole text
		// of an error of no usage.
		err  error
		text string
	}{
		{
			// Pipeline: A prompt without usage fails with the runtime's last words.
			name:  "no_usage",
			agent: &acpAgent{updates: []acp.SessionUpdate{acp.UpdateAgentMessageText("\nquota exceeded\n")}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn}},
			text:  "the engine reported no usage. The Antigravity CLI said: quota exceeded",
		},
		{
			// Pipeline: A prompt without usage and without words is the bare error.
			name:  "no_usage_without_words",
			agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn}},
			text:  "the engine reported no usage.",
		},
		{
			// Pipeline: The Antigravity runtime's failed request fails the call with its text.
			name: "failed_request",
			agent: &acpAgent{
				updates:  []acp.SessionUpdate{acp.UpdateAgentMessageText("\n⚠ agent executor error: generating and executing: request failed: Post \"U\": Bad Gateway\n")},
				response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn},
			},
			text: `the engine reported no usage. The Antigravity CLI said: ⚠ agent executor error: generating and executing: request failed: Post "U": Bad Gateway`,
		},
		{
			name: "no_text_the_application_decides_on", agent: &acpAgent{response: answered},
			want: engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 2200, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"},
		},
		{name: "cut_off", agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonMaxTokens}}, err: engine.ErrCutOff},
		{name: "refused", agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonRefusal}}, err: engine.ErrRefused},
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
				matched = err != nil && strings.HasPrefix(err.Error(), c.text) && (!strings.HasPrefix(c.text, engine.ErrNoUsage.Error()) || err.Error() == c.text)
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

// Pipeline: A built-in tool of the runtime is rejected.
func TestABuiltInToolOfTheRuntimeIsRejected(t *testing.T) {
	t.Parallel()
	a := &acpAgent{asked: []string{"mcp_duq_read_note", "run_command"}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
	e, _ := served(t, a)
	req := conversation
	req.Tools = notes("Reads a note")
	if _, err := e.Step(t.Context(), req); err != nil || !reflect.DeepEqual(a.answers, []string{"allow", "deny"}) {
		t.Errorf("Step(req) = %v and answered the permission requests %q; want nil and allow, then deny", err, a.answers)
	}
}

// Engine rejects a permission request.
func TestACallAfterARejectedBuiltInToolIsAnsweredByTheSameRuntime(t *testing.T) {
	t.Parallel()
	a := &acpAgent{asked: []string{"run_command"}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
	e, starts := served(t, a)
	for i := range 2 {
		if _, err := e.Step(t.Context(), conversation); err != nil {
			t.Fatalf("Step %d after a built-in tool was asked for = %v; want nil", i+1, err)
		}
	}
	if !reflect.DeepEqual(a.answers, []string{"deny", "deny"}) || *starts != 1 {
		t.Errorf("two steps answered the permission requests %q on %d runtimes; want deny twice on one", a.answers, *starts)
	}
}

// Pipeline: A tool of Duq named behind the server's prefix is allowed when offered.
// Pipeline: The tools of a step reach the runtime of a test through Step.
func TestAToolOfDuqNamedBehindTheServersPrefixIsAllowedWhenOffered(t *testing.T) {
	t.Parallel()
	a := &acpAgent{script: &enginetest.Script{Calls: []enginetest.Call{
		{Tools: []enginetest.ToolCall{{Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)}, {Name: "delete_note", Arguments: json.RawMessage(`{}`)}}},
		{Text: "Done.", Usage: dialog.Usage{InputTokens: 7, OutputTokens: 3}},
	}}}
	e, _ := served(t, a)
	provider := notes("Reads a note")
	req := conversation
	req.Tools = provider
	reply, err := e.Step(t.Context(), req)
	parts := reply.Message.Parts
	if err != nil || !reflect.DeepEqual(a.answers, []string{"allow", "deny"}) || len(parts) != 3 ||
		parts[1].Content != `body of {"path":"a.md"}` || reply.Message.Text() != "Done." || len(provider.Calls()) != 1 {
		t.Errorf("Step(req) = %+v, %v after the answers %q; want the call of read_note, its response and Done., allow and deny", reply, err, a.answers)
	}
}

func TestARejectedToolIsLoggedByItsNameOnly(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelWarn}))
	e, _ := logged(t, &acpAgent{asked: []string{"mcp__other__read_note"}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}, log)
	req := conversation
	req.Tools = notes("Reads a note")
	if _, err := e.Step(t.Context(), req); err != nil {
		t.Errorf("Step(req) = %v; want nil", err)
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

// Pipeline: The agent file of the Antigravity CLI is written whole as before.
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
	for i, inherits := range []string{"true", "false"} {
		file := "---\nname: \"duq\"\ndescription: \"Duq\"\nmainAgent: true\nsubagent: false\ninheritMcp: " + inherits +
			"\ntools: []\nmcpServers: []\n---\n# Instructions\n" + conversation.System
		if files[i] != file {
			t.Errorf("Step wrote the agent file\n%s\nwant\n%s", files[i], file)
		}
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
			authorization := ""
			if got := a.servers[len(a.servers)-1]; len(got) == 1 && got[0].Http != nil && len(got[0].Http.Headers) == 1 {
				authorization = got[0].Http.Headers[0].Value
			}
			if !strings.HasPrefix(authorization, "Bearer ") {
				t.Fatalf("the session request names the MCP servers %+v; want Duq's with a bearer token", a.servers[len(a.servers)-1])
			}
			servers = []acp.McpServer{{Http: &acp.McpServerHttpInline{
				Name: "duq", Type: "http", Url: "http://bridge.test/mcp", Headers: []acp.HttpHeader{{Name: "Authorization", Value: authorization}},
			}}}
		}
		want = append(want, servers)
		file, err := a.agentFile()
		if err != nil || !strings.Contains(file, "mcpServers: []") || strings.Contains(file, "Authorization") {
			t.Errorf("Step wrote the agent file\n%s\n%v; want one that names no MCP server and holds no Authorization", file, err)
		}
	}
	if !reflect.DeepEqual(a.servers, want) {
		t.Fatalf("the session requests named the MCP servers %+v; want %+v", a.servers, want)
	}
}
