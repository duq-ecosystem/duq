package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/tools"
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
	// exits makes the runtime exit during a prompt.
	exits bool

	mu      sync.Mutex
	prompts [][]acp.ContentBlock
}

func (a *acpAgent) Initialize(context.Context, acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{ProtocolVersion: acp.ProtocolVersionNumber, AuthMethods: []acp.AuthMethod{}}, nil
}

func (a *acpAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: "s1"}, a.opened
}

func (a *acpAgent) LoadSession(context.Context, acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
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
		if _, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
			SessionId: req.SessionId,
			ToolCall:  acp.ToolCallUpdate{ToolCallId: "t1", Name: acp.PatchSet(a.asked)},
			Options: []acp.PermissionOption{
				{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
				{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
			},
		}); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return a.response, nil
}

// served returns an engine whose every start of the runtime connects it to a; it reports the number of starts.
func served(t *testing.T, a *acpAgent) (*Engine, *int) {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	eng, err := New(adapter.Config{Model: "model", Timeout: time.Minute, Log: log, Place: adapter.Place{Command: "/runtime/agy", Dir: t.TempDir()}})
	e, ok := eng.(*Engine)
	if err != nil || !ok {
		t.Fatalf("New returned %T, %v", eng, err)
	}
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
	digest := func(description string) string {
		return toolsDigest([]tools.Tool{
			{Name: "a", Description: description, InputSchema: json.RawMessage(`{"type":"object"}`)},
			{Name: "b", Description: "Does b", InputSchema: json.RawMessage(`{"type":"object"}`)},
		})
	}
	const url = "http://127.0.0.1:5000/mcp"
	rt := &runtime{system: "System text.", offer: mcpbridge.Offer{URL: url}, digest: digest("Does a")}

	if !rt.serves("System text.", url, digest("Does a")) {
		t.Fatal("the runtime is not kept for the same system text, address and tools")
	}
	if rt.serves("System text.", url, digest("Does a otherwise")) {
		t.Fatal("the runtime is kept for a tool of another description")
	}
}
