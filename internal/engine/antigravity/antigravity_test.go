package antigravity

import (
	"bytes"
	"cmp"
	"context"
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
	"testing/synctest"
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
	// prompt, when it is set, answers the n-th prompt in place of the fields above.
	prompt func(context.Context, int, acp.PromptRequest) (acp.PromptResponse, error)
	// version is the version the runtime names; empty is 1.5.32.
	version string
	// running is the script being played, which is given the prompts that come meanwhile, and nil while there is none.
	running *playback
	// playing counts the scripts being played, which end with the connection.
	playing sync.WaitGroup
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
	return acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersionNumber, AuthMethods: []acp.AuthMethod{},
		AgentInfo: &acp.Implementation{Name: "agy", Version: cmp.Or(a.version, "1.5.32")},
	}, nil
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
	n := len(a.prompts) - 1
	a.mu.Unlock()
	if a.prompt != nil {
		return a.prompt(ctx, n, req)
	}
	if a.exits {
		return acp.PromptResponse{}, a.out.Close()
	}
	if a.script != nil {
		return a.converse(ctx, req)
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
	var before io.Closer
	e.Start = processtest.Spawn(func([]string, []string) *process.Process {
		starts++
		if before != nil {
			// The runtime before has been killed: its connection ends, and with it the script it plays.
			if err := before.Close(); err != nil {
				t.Errorf("closing the input of the killed runtime: %v", err)
			}
			a.playing.Wait()
		}
		input, toAgent := io.Pipe()
		before = toAgent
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
			name: "no_text_the_application_decides_on", agent: &acpAgent{response: answered},
			want: engine.Reply{Message: engine.Message(false, "", ""), Usage: dialog.Usage{InputTokens: 2200, OutputTokens: 50, CacheReadInputTokens: 1000}, Session: "s1"},
		},
		{name: "cut_off", agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonMaxTokens}}, want: engine.Reply{Usage: dialog.Usage{UsageState: dialog.UsageUnavailable}}, err: engine.ErrCutOff},
		{name: "refused", agent: &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonRefusal}}, want: engine.Reply{Usage: dialog.Usage{UsageState: dialog.UsageUnavailable}}, err: engine.ErrRefused},
		{name: "failed_session", agent: &acpAgent{opened: sessionErr}, text: "the runtime failed: \"details\""},
		{name: "exit", agent: &acpAgent{exits: true}, want: engine.Reply{Usage: dialog.Usage{UsageState: dialog.UsageUnavailable}}, text: "the engine exited: "},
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

// Pipeline: A usage update of the Antigravity runtime without its turn usage fails the step.
func TestAUsageUpdateWithoutItsTurnUsageFailsTheStep(t *testing.T) {
	t.Parallel()
	e, _ := served(t, &acpAgent{
		updates:  []acp.SessionUpdate{{UsageUpdate: &acp.SessionUsageUpdate{Meta: acp.Meta{"antigravity": json.RawMessage(`{}`)}}}},
		response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage},
	})
	want := "the Antigravity CLI reported a usage update without its turn usage."
	if reply, err := e.Step(t.Context(), conversation); err == nil || err.Error() != want {
		t.Errorf("Step(conversation) = %+v, %v; want the error %q", reply, err, want)
	}
}

// Pipeline: A runtime that takes no later prompt is sent none.
func TestARuntimeThatTakesNoSecondPromptIsSentNone(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"1.5.30", "1.4.99", "a development build"} {
		joining := make(chan dialog.Message, 1)
		joining <- dialog.TextMessage(dialog.User, "not that file")
		a := &acpAgent{version: version, updates: []acp.SessionUpdate{acp.UpdateAgentMessageText("Done.")}, response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
		e, _ := served(t, a)
		req := conversation
		req.Joining = joining
		if reply, err := e.Step(t.Context(), req); err != nil || reply.Joined != 0 || len(a.prompts) != 1 || len(joining) != 1 {
			t.Errorf("Step(req) with the version %q = %+v, %v after %d prompts, %d messages left; want 0 joined, nil, 1 and 1", version, reply, err, len(a.prompts), len(joining))
		}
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

// Pipeline: Another description of a tool starts another runtime.
// Pipeline: The Antigravity adapter starts the runtime again for other tools.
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

// Pipeline: A rejected tool is logged by its name.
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
// Pipeline: The Antigravity adapter asks the runtime for Duq's tools whole.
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
		file := "---\nname: \"duq\"\ndescription: \"Duq\"\nmainAgent: true\nsubagent: false\nexcludeDefaultComponents: true\ninheritMcp: " + inherits +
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

// Pipeline: Antigravity uses distinct agent files per slot.
func TestSlotIsolatesAgentFileAndFlag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := slog.New(slog.DiscardHandler)
	type slotRun struct {
		slot     string
		wantName string
		args     []string
		err      error
	}
	runs := []*slotRun{
		{slot: "", wantName: "duq"},
		{slot: "cheap", wantName: "duq-cheap"},
	}
	var wg sync.WaitGroup
	for _, r := range runs {
		wg.Add(1)
		go func(r *slotRun) {
			defer wg.Done()
			a := &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
			bridge := &processtest.Bridge{}
			e := newEngine(adapter.Config{
				Model: "model", Slot: r.slot, Timeout: time.Minute, Log: log,
				Place: adapter.Place{Command: "/runtime/agy", Dir: dir},
			}, bridge.Listen)
			e.Start = processtest.Spawn(func(args, _ []string) *process.Process {
				r.args = args
				input, toAgent := io.Pipe()
				proc, out := processtest.Awaiting(log, toAgent)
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
			_, r.err = e.Step(t.Context(), conversation)
		}(r)
	}
	wg.Wait()
	for _, r := range runs {
		if r.err != nil {
			t.Fatalf("slot %q Step = %v; want nil", r.slot, r.err)
		}
		if !slices.Contains(r.args, "--agent") || !slices.Contains(r.args, r.wantName) {
			t.Errorf("slot %q started with args %q; want --agent %s", r.slot, r.args, r.wantName)
		}
		data, err := os.ReadFile(filepath.Join(dir, ".gemini", "config", "agents", r.wantName+".md")) //nolint:gosec // G304: test temp dir path.
		if err != nil {
			t.Fatalf("slot %q reading agent file: %v", r.slot, err)
		}
		if !strings.Contains(string(data), "name: \""+r.wantName+"\"") {
			t.Errorf("slot %q agent file = %q; want name %q", r.slot, string(data), r.wantName)
		}
	}
}

// Pipeline: A later prompt refused after the open prompt answered leaves the step to the open one.
func TestALaterPromptRefusedAfterTheOpenOneAnsweredLeavesTheStepToTheOpenOne(t *testing.T) {
	t.Parallel()
	turnMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": *promptUsage}})
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		secondArrived := make(chan struct{})
		gate := make(chan struct{})
		var a *acpAgent
		a = &acpAgent{prompt: func(ctx context.Context, n int, req acp.PromptRequest) (acp.PromptResponse, error) {
			uCtx := context.WithoutCancel(ctx)
			if n == 0 {
				if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("First answer."),
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: turnMeta}},
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				<-secondArrived
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}, nil
			}
			if n == 1 {
				close(secondArrived)
			}
			<-gate
			return acp.PromptResponse{}, acp.NewRequestError(-32603, "Can't add this prompt", nil)
		}}
		go func() {
			<-secondArrived
			synctest.Wait()
			close(gate)
		}()
		e, _ := served(t, a)
		joining := make(chan dialog.Message, 2)
		joining <- dialog.TextMessage(dialog.User, "second")
		joining <- dialog.TextMessage(dialog.User, "third")
		req := conversation
		req.Joining = joining
		reply, err := e.Step(t.Context(), req)
		wantUsage := dialog.Usage{InputTokens: 2200, OutputTokens: 50, CacheReadInputTokens: 1000}
		if err != nil || reply.Message.Text() != "First answer." || reply.Usage != wantUsage ||
			reply.Joined != 0 || len(joining) != 1 || len(a.prompts) != 2 {
			t.Errorf("Step(req) = %+v, %v (%d left, %d prompts); want First answer., usage %+v, 0 joined, 1 left, 2 prompts",
				reply, err, len(joining), len(a.prompts), wantUsage)
		}
	})
}

func TestALaterPromptWhenTheRuntimeExitsAfterTheOpenOneAnsweredFailsTheStep(t *testing.T) {
	t.Parallel()
	turnMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": *promptUsage}})
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		secondArrived := make(chan struct{})
		gate := make(chan struct{})
		var a *acpAgent
		a = &acpAgent{prompt: func(ctx context.Context, n int, req acp.PromptRequest) (acp.PromptResponse, error) {
			uCtx := context.WithoutCancel(ctx)
			if n == 0 {
				if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("First answer."),
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: turnMeta}},
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				<-secondArrived
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}, nil
			}
			close(secondArrived)
			<-gate
			return acp.PromptResponse{}, a.out.Close()
		}}
		go func() {
			<-secondArrived
			synctest.Wait()
			close(gate)
		}()
		e, _ := served(t, a)
		joining := make(chan dialog.Message, 1)
		joining <- dialog.TextMessage(dialog.User, "second")
		req := conversation
		req.Joining = joining
		if reply, err := e.Step(t.Context(), req); err == nil || !strings.HasPrefix(err.Error(), "the engine exited") {
			t.Errorf("Step(req) = %+v, %v; want an error starting with \"the engine exited\"", reply, err)
		}
	})
}

// Pipeline: Antigravity seeds a fresh ACP session larger than one Prompt RPC in chunks
func TestPipelineAntigravitySeedsAFreshACPSessionLargerThanOnePromptRPCInChunks(t *testing.T) {
	t.Parallel()
	turnMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": *promptUsage}})
	if err != nil {
		t.Fatal(err)
	}
	var a *acpAgent
	a = &acpAgent{prompt: func(ctx context.Context, _ int, req acp.PromptRequest) (acp.PromptResponse, error) {
		if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: turnMeta}},
		}); err != nil {
			return acp.PromptResponse{}, err
		}
		allowed, err := a.ask(ctx, req.SessionId, "mcp_duq_read_note")
		if err != nil {
			return acp.PromptResponse{}, err
		}
		if allowed {
			if err := a.callTool(ctx, "read_note", json.RawMessage(`{"path":"final.md"}`)); err != nil {
				return acp.PromptResponse{}, err
			}
			if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("Final answer."),
			}); err != nil {
				return acp.PromptResponse{}, err
			}
		} else {
			if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("seed-ack-dropped"),
			}); err != nil {
				return acp.PromptResponse{}, err
			}
		}
		return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}, nil
	}}

	e, _ := served(t, a)
	provider := notes("Reads a note")
	largeTurn := strings.Repeat("история-", 18_000) + "\n"
	req := engine.Request{
		System: "System.",
		Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, largeTurn),
			dialog.TextMessage(dialog.Assistant, largeTurn),
			dialog.TextMessage(dialog.User, "What does final.md say?"),
		},
		Tools: provider,
	}
	var watched []string
	req.Watch = func(m dialog.Message) { watched = append(watched, m.Text()) }

	reply, err := e.Step(t.Context(), req)
	if err != nil {
		t.Fatalf("Step(large fresh session) = %v; want nil", err)
	}
	if len(a.prompts) < 3 {
		t.Fatalf("got %d ACP prompts; want >= 3 (2+ seed chunks + final active prompt)", len(a.prompts))
	}
	var reconstructed strings.Builder
	for i, blocks := range a.prompts {
		if len(blocks) != 1 || blocks[0].Text == nil {
			t.Fatalf("prompt %d blocks = %+v; want 1 text block", i, blocks)
		}
		chunk := blocks[0].Text.Text
		if len(chunk) == 0 || len(chunk) > maxPromptBytes {
			t.Errorf("prompt %d len = %d; want 1..%d", i, len(chunk), maxPromptBytes)
		}
		reconstructed.WriteString(chunk)
	}
	if last := a.prompts[len(a.prompts)-1][0].Text.Text; last != "What does final.md say?" {
		t.Errorf("final prompt = %q; want exact latest owner message", last)
	}
	wantAnswers := append(slices.Repeat([]string{"deny"}, len(a.prompts)-1), "allow")
	if !slices.Equal(a.answers, wantAnswers) {
		t.Errorf("permission answers = %v; want %v (tools disabled during seeding, enabled on final prompt)", a.answers, wantAnswers)
	}
	if len(provider.Calls()) != 1 {
		t.Errorf("tool calls = %d; want 1 on final prompt only", len(provider.Calls()))
	}
	if slices.Contains(watched, "seed-ack-dropped") || reply.Message.Text() != "Final answer." {
		t.Errorf("reply text = %q, watched = %v; want Final answer. without seed ack leakage", reply.Message.Text(), watched)
	}
	if reconstructed.Len() <= maxPromptBytes {
		t.Errorf("reconstructed transcript len = %d; want > %d", reconstructed.Len(), maxPromptBytes)
	}
	n := int64(len(a.prompts))
	wantUsage := dialog.Usage{InputTokens: 2200 * n, OutputTokens: 50 * n, CacheReadInputTokens: 1000 * n}
	if reply.Usage != wantUsage {
		t.Errorf("seeded step usage = %+v; want %+v across %d prompts", reply.Usage, wantUsage, n)
	}
}

// Pipeline: Usage invariant and extended token fields survive all engine adapters and remote transport
func TestAntigravityUsageDetailsAndPartialErrorPreservation(t *testing.T) {
	t.Parallel()
	t.Run("usage_mapping", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			in   *acp.Usage
			want dialog.Usage
		}{
			{name: "nil", in: nil, want: dialog.Usage{UsageState: dialog.UsageUnavailable}},
			{
				name: "cache_read_write_and_thought",
				in: &acp.Usage{
					InputTokens:       100,
					OutputTokens:      80,
					CachedReadTokens:  acp.Ptr[int64](400),
					CachedWriteTokens: acp.Ptr[int64](50),
					ThoughtTokens:     acp.Ptr[int64](30),
				},
				want: dialog.Usage{
					InputTokens:              550,
					OutputTokens:             80,
					CacheReadInputTokens:     400,
					CacheCreationInputTokens: 50,
					ReasoningOutputTokens:    30,
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := usage(tc.in); got != tc.want {
					t.Errorf("usage(%+v) = %+v; want %+v", tc.in, got, tc.want)
				}
			})
		}
	})

	t.Run("total_deduplicates_replaced_by_index_and_preserves_unflushed_counted", func(t *testing.T) {
		t.Parallel()
		// Deliberately make counted[0] differ from replaced[0] to prove deduplication uses replacedCountedLen rather than value equality.
		replaced := &acp.Usage{InputTokens: 105, OutputTokens: 22, CachedReadTokens: acp.Ptr[int64](50), CachedWriteTokens: acp.Ptr[int64](10), ThoughtTokens: acp.Ptr[int64](5)}
		staleTurn := &acp.Usage{InputTokens: 100, OutputTokens: 20, CachedReadTokens: acp.Ptr[int64](50), CachedWriteTokens: acp.Ptr[int64](10), ThoughtTokens: acp.Ptr[int64](5)}
		inFlight := &acp.Usage{InputTokens: 40, OutputTokens: 12, CachedReadTokens: acp.Ptr[int64](20), ThoughtTokens: acp.Ptr[int64](3)}
		c := newCall("s1", nil)
		c.replaced = []dialog.Usage{usage(replaced)}
		c.replacedCountedLen = 1
		c.counted = []dialog.Usage{usage(staleTurn)}
		wantOnlyReplaced := dialog.Usage{InputTokens: 165, OutputTokens: 22, CacheReadInputTokens: 50, CacheCreationInputTokens: 10, ReasoningOutputTokens: 5}
		if got := c.total(nil); got != wantOnlyReplaced {
			t.Errorf("c.total(nil) without unflushed = %+v; want %+v", got, wantOnlyReplaced)
		}
		c.counted = append(c.counted, usage(inFlight))
		want := dialog.Usage{InputTokens: 225, OutputTokens: 34, CacheReadInputTokens: 70, CacheCreationInputTokens: 10, ReasoningOutputTokens: 8}
		if got := c.total(nil); got != want {
			t.Errorf("c.total(nil) with unflushed = %+v; want %+v", got, want)
		}
		final := &acp.Usage{InputTokens: 70, OutputTokens: 15, CachedReadTokens: acp.Ptr[int64](30)}
		wantFinal := dialog.Usage{InputTokens: 265, OutputTokens: 37, CacheReadInputTokens: 80, CacheCreationInputTokens: 10, ReasoningOutputTokens: 5}
		if got := c.total(final); got != wantFinal {
			t.Errorf("c.total(final) = %+v; want %+v", got, wantFinal)
		}
	})

	t.Run("seed_chunk_unavailable_before_valid_chunk", func(t *testing.T) {
		t.Parallel()
		seed := dialog.Usage{UsageState: dialog.UsageUnavailable}
		valid := dialog.Usage{InputTokens: 300, OutputTokens: 10, CacheCreationInputTokens: 40, ReasoningOutputTokens: 4}
		if got := seed.Add(valid); got != valid {
			t.Errorf("unavailable.Add(valid) = %+v; want %+v", got, valid)
		}
		a := &acpAgent{prompt: func(_ context.Context, n int, _ acp.PromptRequest) (acp.PromptResponse, error) {
			if n == 0 {
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &acp.Usage{}}, nil
			}
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &acp.Usage{
				InputTokens: 260, OutputTokens: 10, CachedWriteTokens: acp.Ptr[int64](40), ThoughtTokens: acp.Ptr[int64](4),
			}}, nil
		}}
		e, _ := served(t, a)
		largeTurn := strings.Repeat("a", 180_000) + "\n"
		req := engine.Request{
			System: "System.",
			Messages: []dialog.Message{
				dialog.TextMessage(dialog.User, largeTurn),
				dialog.TextMessage(dialog.Assistant, largeTurn),
				dialog.TextMessage(dialog.User, "last"),
			},
		}
		reply, err := e.Step(t.Context(), req)
		want := dialog.Usage{InputTokens: 600, OutputTokens: 20, CacheCreationInputTokens: 80, ReasoningOutputTokens: 8}
		if err != nil || reply.Usage != want {
			t.Errorf("Step() = %+v, %v; want usage %+v, nil", reply.Usage, err, want)
		}
	})

	t.Run("seed_chunk_failure_preserves_prior_chunk_usage", func(t *testing.T) {
		t.Parallel()
		a := &acpAgent{prompt: func(_ context.Context, n int, _ acp.PromptRequest) (acp.PromptResponse, error) {
			if n == 0 {
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &acp.Usage{
					InputTokens: 300, OutputTokens: 10, CachedWriteTokens: acp.Ptr[int64](40), ThoughtTokens: acp.Ptr[int64](4),
				}}, nil
			}
			return acp.PromptResponse{}, acp.NewRequestError(-32603, "seed boom", nil)
		}}
		e, _ := served(t, a)
		largeTurn := strings.Repeat("a", 180_000) + "\n"
		req := engine.Request{
			System: "System.",
			Messages: []dialog.Message{
				dialog.TextMessage(dialog.User, largeTurn),
				dialog.TextMessage(dialog.Assistant, largeTurn),
				dialog.TextMessage(dialog.User, "last"),
			},
		}
		reply, err := e.Step(t.Context(), req)
		want := dialog.Usage{InputTokens: 340, OutputTokens: 10, CacheCreationInputTokens: 40, ReasoningOutputTokens: 4}
		if err == nil || reply.Usage != want {
			t.Errorf("Step() = %+v, %v; want usage %+v and error", reply.Usage, err, want)
		}
	})

	t.Run("prompt_error_after_turn_usage_preserves_usage", func(t *testing.T) {
		t.Parallel()
		turn := acp.Usage{InputTokens: 200, OutputTokens: 15, CachedReadTokens: acp.Ptr[int64](100), ThoughtTokens: acp.Ptr[int64](6)}
		turnMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": turn}})
		if err != nil {
			t.Fatal(err)
		}
		var a *acpAgent
		a = &acpAgent{prompt: func(ctx context.Context, _ int, req acp.PromptRequest) (acp.PromptResponse, error) {
			if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: turnMeta}},
			}); err != nil {
				return acp.PromptResponse{}, err
			}
			return acp.PromptResponse{}, acp.NewRequestError(-32603, "dropped", nil)
		}}
		e, _ := served(t, a)
		reply, err := e.Step(t.Context(), conversation)
		want := dialog.Usage{InputTokens: 300, OutputTokens: 15, CacheReadInputTokens: 100, ReasoningOutputTokens: 6}
		if err == nil || reply.Usage != want {
			t.Errorf("Step() = %+v, %v; want usage %+v and error", reply.Usage, err, want)
		}
	})
}
