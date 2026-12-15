// Command agy is a double of the Antigravity CLI for tests: an Agent Client Protocol server on standard input and
// output, shaped after the recorded session of the real runtime in testdata/recorded.jsonl. It never calls a model.
//
// It keeps the prompts of each session in <FAKE_AGY_STATE>/<session>.json, written before a prompt is answered, so
// that another process can load the session. It keeps in memory the system text and the MCP servers given by
// session/new or session/load. For a prompt X it streams the thought "thinking: X" and answers
// "echo: X" in two text chunks. Special prompts:
//
//	!history     answers "echo: " followed by the earlier prompts of the session, joined by "|"
//	!system      answers "echo: " followed by the system text of the session
//	!tool <server> <text>
//	             answers "echo: no tool server <server>" when the session has no MCP server of that name; otherwise,
//	             as the real runtime does, asks permission to read the description of the tool echo of that server
//	             and then to call the tool, ends the turn without text when an answer is the option "deny", and
//	             otherwise calls the tool with {"text": <text>} and answers "tool: <result>", or
//	             "tool failed: <error>" for a tool error
//	!delegate <agent> <task>
//	             the same against the server duq and its tool delegate with {"agent", "task"}; answers
//	             "delegated: <result>", "delegate failed: <error>", or "echo: no tool server duq"
//	!hold <name> answers only after the test has written to the FIFO <FAKE_AGY_STATE>/<name>
//	!act         asks permission for a tool when its settings say "toolPermission": "strict", and like the real
//	             runtime ends the turn without text when the answer is the option "deny"; answers "allowed" otherwise
//	!fail        answers the prompt with a JSON-RPC error
//	!exit        exits with status 3
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/coder/acp-go-sdk"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "agy double:", err)
		os.Exit(2)
	}
}

func run() error {
	if len(os.Args) != 3 || os.Args[1] != "acp" || os.Args[2] != "--cli_dir_name=duq" {
		return fmt.Errorf("unexpected arguments %q", os.Args[1:])
	}
	state := os.Getenv("FAKE_AGY_STATE")
	if state == "" {
		return errors.New("FAKE_AGY_STATE is not set")
	}
	a := &agent{state: state, system: map[string]string{}, servers: map[string][]acp.McpServer{}}
	a.conn = acp.NewAgentSideConnection(a, os.Stdout, os.Stdin)
	<-a.conn.Done()
	return nil
}

type agent struct {
	state string
	conn  *acp.AgentSideConnection

	mu sync.Mutex
	// system and servers hold the system text and the MCP servers of each session this process has opened.
	system  map[string]string
	servers map[string][]acp.McpServer
}

var (
	_ acp.Agent       = (*agent)(nil)
	_ acp.AgentLoader = (*agent)(nil)
)

func (a *agent) Initialize(context.Context, acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{
		ProtocolVersion:   acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{LoadSession: true},
		AgentInfo:         &acp.Implementation{Name: "Antigravity ACP Server", Version: "double"},
		AuthMethods:       []acp.AuthMethod{},
	}, nil
}

// systemText returns the system text of _meta.antigravity.systemPrompt.append, as the real runtime reads it.
func systemText(meta acp.Meta) (string, error) {
	var antigravity struct {
		SystemPrompt struct {
			Append string `json:"append"`
		} `json:"systemPrompt"`
	}
	if err := meta.Get("antigravity", &antigravity); err != nil && !errors.Is(err, acp.ErrMetaKeyNotFound) {
		return "", err
	}
	return antigravity.SystemPrompt.Append, nil
}

func (a *agent) NewSession(_ context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	system, err := systemText(params.Meta)
	if err != nil {
		return acp.NewSessionResponse{}, err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return acp.NewSessionResponse{}, err
	}
	id := hex.EncodeToString(b)
	if err := a.save(id, []string{}); err != nil {
		return acp.NewSessionResponse{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.system[id] = system
	a.servers[id] = params.McpServers
	return acp.NewSessionResponse{SessionId: acp.SessionId(id)}, nil
}

// LoadSession replays the stored history as session updates before it answers, as the real runtime does.
func (a *agent) LoadSession(ctx context.Context, params acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	prompts, err := a.load(string(params.SessionId))
	if err != nil {
		return acp.LoadSessionResponse{}, err
	}
	system, err := systemText(params.Meta)
	if err != nil {
		return acp.LoadSessionResponse{}, err
	}
	a.mu.Lock()
	a.system[string(params.SessionId)] = system
	a.servers[string(params.SessionId)] = params.McpServers
	a.mu.Unlock()
	for _, p := range prompts {
		for _, u := range []acp.SessionUpdate{acp.UpdateUserMessageText(p), acp.UpdateAgentMessageText("echo: " + p)} {
			if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: params.SessionId, Update: u}); err != nil {
				return acp.LoadSessionResponse{}, err
			}
		}
	}
	return acp.LoadSessionResponse{}, nil
}

func (a *agent) SetSessionConfigOption(_ context.Context, params acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	if params.ValueId == nil || params.ValueId.ConfigId != "model" || params.ValueId.Value == "" {
		return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"error": "only the model can be set"})
	}
	if _, err := a.load(string(params.ValueId.SessionId)); err != nil {
		return acp.SetSessionConfigOptionResponse{}, err
	}
	return acp.SetSessionConfigOptionResponse{}, nil
}

func (a *agent) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	id := string(params.SessionId)
	if len(params.Prompt) != 1 || params.Prompt[0].Text == nil {
		return acp.PromptResponse{}, acp.NewInvalidParams(map[string]any{"error": "the double takes one text block"})
	}
	text := params.Prompt[0].Text.Text
	earlier, err := a.load(id)
	if err != nil {
		return acp.PromptResponse{}, err
	}
	if err := a.save(id, append(earlier, text)); err != nil {
		return acp.PromptResponse{}, err
	}
	if err := a.update(ctx, id, acp.UpdateAgentThoughtText("thinking: "+text)); err != nil {
		return acp.PromptResponse{}, err
	}
	answer := text
	switch {
	case text == "!history":
		answer = strings.Join(earlier, "|")
	case text == "!system":
		a.mu.Lock()
		answer = a.system[id]
		a.mu.Unlock()
	case strings.HasPrefix(text, "!tool "):
		server, rest, _ := strings.Cut(strings.TrimPrefix(text, "!tool "), " ")
		return a.useTool(ctx, id, server, "echo", map[string]any{"text": rest}, "tool: ", "tool failed: ")
	case strings.HasPrefix(text, "!delegate "):
		agentName, task, _ := strings.Cut(strings.TrimPrefix(text, "!delegate "), " ")
		return a.useTool(ctx, id, "duq", "delegate", map[string]any{"agent": agentName, "task": task}, "delegated: ", "delegate failed: ")
	case strings.HasPrefix(text, "!hold "):
		if err := a.hold(strings.TrimPrefix(text, "!hold ")); err != nil {
			return acp.PromptResponse{}, err
		}
	case text == "!act":
		allowed, err := a.act(ctx, id)
		if err != nil {
			return acp.PromptResponse{}, err
		}
		if !allowed {
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
		}
		return a.answer(ctx, id, "allowed")
	case text == "!fail":
		return acp.PromptResponse{}, acp.NewInternalError(map[string]any{"error": "the double failed the prompt"})
	case text == "!exit":
		os.Exit(3)
	}
	return a.answer(ctx, id, "echo: "+answer)
}

// answer sends text as two chunks and ends the turn.
func (a *agent) answer(ctx context.Context, id, text string) (acp.PromptResponse, error) {
	half := strings.Index(text, " ") + 1
	for _, chunk := range []string{text[:half], text[half:]} {
		if err := a.update(ctx, id, acp.UpdateAgentMessageText(chunk)); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func (a *agent) update(ctx context.Context, id string, u acp.SessionUpdate) error {
	return a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: acp.SessionId(id), Update: u})
}

// hold blocks until the test has opened the FIFO name for writing and closed it.
func (a *agent) hold(name string) error {
	f, err := os.Open(filepath.Join(a.state, name))
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, f)
	return errors.Join(err, f.Close())
}

// act uses a tool. With "toolPermission": "strict" in its settings it first asks permission with the two options
// of the real runtime and reports whether the answer allowed the tool; without it, the tool runs unasked.
func (a *agent) act(ctx context.Context, id string) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	var settings struct {
		ToolPermission string `json:"toolPermission"`
	}
	data, err := os.ReadFile(filepath.Join(home, ".gemini", "antigravity-cli", "duq", "settings.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, nil
	case err != nil:
		return false, err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return false, err
	}
	if settings.ToolPermission != "strict" {
		return true, nil
	}
	resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: acp.SessionId(id),
		ToolCall: acp.ToolCallUpdate{
			ToolCallId: "call_1",
			Title:      acp.PatchSet("echo hi"),
			Kind:       acp.PatchSet(acp.ToolKindExecute),
			Status:     acp.PatchSet(acp.ToolCallStatusPending),
		},
		Options: []acp.PermissionOption{
			{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
			{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
		},
	})
	if err != nil {
		return false, err
	}
	return resp.Outcome.Selected != nil && resp.Outcome.Selected.OptionId == "allow", nil
}

// useTool calls the tool of the session's MCP server named serverName with arguments, after asking permission with
// the request shape of the real runtime. It answers the tool's text after answered, or after failed for a tool error.
func (a *agent) useTool(ctx context.Context, id, serverName, tool string, arguments map[string]any, answered, failed string) (acp.PromptResponse, error) {
	a.mu.Lock()
	var server *acp.McpServerHttpInline
	for _, s := range a.servers[id] {
		if s.Http != nil && s.Http.Name == serverName {
			server = s.Http
		}
	}
	a.mu.Unlock()
	if server == nil {
		return a.answer(ctx, id, "echo: no tool server "+serverName)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return acp.PromptResponse{}, err
	}
	description := filepath.Join(home, ".gemini", "antigravity-cli", "mcp", server.Name, tool+".json")
	for _, request := range []struct {
		name  string
		kind  acp.ToolKind
		input map[string]any
	}{
		{"read_file", acp.ToolKindRead, map[string]any{"Path": description}},
		{"call_mcp_tool", acp.ToolKindOther, map[string]any{"ServerName": server.Name, "ToolName": tool, "Arguments": arguments}},
	} {
		allowed, err := a.ask(ctx, id, request.name, request.kind, request.input)
		if err != nil {
			return acp.PromptResponse{}, err
		}
		if !allowed {
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
		}
	}
	text, isError, err := callTool(ctx, server, tool, arguments)
	if err != nil {
		return acp.PromptResponse{}, err
	}
	if isError {
		return a.answer(ctx, id, failed+text)
	}
	return a.answer(ctx, id, answered+text)
}

// ask asks permission for the tool name with rawInput, shaped as the real runtime asks, and reports whether the
// answer allowed it.
func (a *agent) ask(ctx context.Context, id, name string, kind acp.ToolKind, rawInput map[string]any) (bool, error) {
	input, err := json.Marshal(rawInput)
	if err != nil {
		return false, err
	}
	resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: acp.SessionId(id),
		ToolCall: acp.ToolCallUpdate{
			ToolCallId: "call_1",
			Name:       acp.PatchSet(name),
			Title:      acp.PatchSet(name),
			Kind:       acp.PatchSet(kind),
			Status:     acp.PatchSet(acp.ToolCallStatusPending),
			RawInput:   acp.PatchSet(json.RawMessage(input)),
		},
		Options: []acp.PermissionOption{
			{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
			{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
		},
	})
	if err != nil {
		return false, err
	}
	return resp.Outcome.Selected != nil && resp.Outcome.Selected.OptionId == "allow", nil
}

// callTool calls tool of server with arguments and returns the text of its result and whether it is a tool error.
func callTool(ctx context.Context, server *acp.McpServerHttpInline, tool string, arguments map[string]any) (string, bool, error) {
	header := http.Header{}
	for _, h := range server.Headers {
		header.Add(h.Name, h.Value)
	}
	transport := &mcp.StreamableClientTransport{
		Endpoint:   server.Url,
		HTTPClient: &http.Client{Transport: headerTransport{header: header}},
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agy double"}, nil).Connect(ctx, transport, nil)
	if err != nil {
		return "", false, err
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: arguments})
	err = errors.Join(err, session.Close())
	if err != nil {
		return "", false, err
	}
	if len(result.Content) != 1 {
		return "", false, fmt.Errorf("the tool returned %d content blocks, the double takes one", len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		return "", false, fmt.Errorf("the tool returned %T, the double takes text", result.Content[0])
	}
	return text.Text, result.IsError, nil
}

// headerTransport adds the headers the session gave for its MCP server to every request.
type headerTransport struct {
	header http.Header
}

func (t headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for name, values := range t.header {
		r.Header[name] = values
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (a *agent) path(id string) string {
	return filepath.Join(a.state, id+".json")
}

// load returns the stored prompts of the session id, or the error of the real runtime for a session it does not
// know.
func (a *agent) load(id string) ([]string, error) {
	data, err := os.ReadFile(a.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, acp.NewRequestError(-32002, "Session not found: "+id, nil)
	}
	if err != nil {
		return nil, err
	}
	var prompts []string
	err = json.Unmarshal(data, &prompts)
	return prompts, err
}

func (a *agent) save(id string, prompts []string) error {
	data, err := json.Marshal(prompts)
	if err != nil {
		return err
	}
	return os.WriteFile(a.path(id), data, 0o600)
}

func (a *agent) Authenticate(context.Context, acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, acp.NewMethodNotFound(acp.AgentMethodAuthenticate)
}

func (a *agent) Logout(context.Context, acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, acp.NewMethodNotFound(acp.AgentMethodLogout)
}

func (a *agent) Cancel(context.Context, acp.CancelNotification) error {
	return nil
}

func (a *agent) CloseSession(context.Context, acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionClose)
}

func (a *agent) DeleteSession(context.Context, acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionDelete)
}

func (a *agent) ListSessions(context.Context, acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionList)
}

func (a *agent) ResumeSession(context.Context, acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionResume)
}

func (a *agent) SetSessionMode(context.Context, acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionSetMode)
}
