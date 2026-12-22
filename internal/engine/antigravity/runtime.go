package antigravity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// runtime is one process of the runtime and the connection to it.
type runtime struct {
	cfg    adapter.Config
	system string
	// offer is the offer of the tools when the process started.
	offer mcpbridge.Offer
	proc  *process.Process
	conn  *acp.ClientSideConnection
	// sessions holds the sessions this process has created or loaded.
	sessions map[string]bool

	mu sync.Mutex
	// call is the running prompt. An update outside it, such as the history the runtime replays while it loads a
	// session, is dropped.
	call *call
}

// call collects what the runtime sends during one prompt.
type call struct {
	session  acp.SessionId
	thought  strings.Builder
	text     strings.Builder
	rejected bool
	// lastChunk is the text of the latest message chunk. When the runtime's model request fails, the runtime writes
	// what failed as one message chunk and ends the prompt without usage.
	lastChunk string
	// watch, when set, gets the model's message after every chunk.
	watch func(dialog.Message)
}

// message returns the model's message as it stands: a reasoning part when it thought, then a text part when it wrote
// any.
func (c *call) message() dialog.Message {
	return engine.Message(c.thought.Len() > 0, c.thought.String(), c.text.String())
}

// Process returns the runtime's process.
func (rt *runtime) Process() *process.Process { return rt.proc }

// start starts the process with the agent file of system already written, and initializes the connection. The
// process outlives ctx: it stops with the engine's Stop or Close.
func (e *Engine) start(ctx context.Context, system string, offer mcpbridge.Offer) (*runtime, error) {
	cfg := e.cfg
	cmd := command(context.WithoutCancel(ctx), cfg,
		"acp", "--cli_dir_name="+settingsDir, "--agent", agentName, "--include-default-customizations=false")
	proc, err := e.spawn(cmd, cfg.Log)
	if err != nil {
		return nil, err
	}
	rt := &runtime{cfg: cfg, system: system, offer: offer, proc: proc, sessions: map[string]bool{}}
	rt.conn = acp.NewClientSideConnection(rt, proc.Stdin, proc.Stdout)
	rt.conn.SetLogger(cfg.Log)
	if _, err := rt.conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		return nil, errors.Join(rt.cause(err), proc.Stop())
	}
	return rt, nil
}

// serves reports whether the process was started for the system text, the MCP bridge's address and the tools of
// offer, each with its name, description and input schema, so that it is kept for a call of them.
func (rt *runtime) serves(system string, offer mcpbridge.Offer) bool {
	return rt.system == system && rt.offer.URL == offer.URL && slices.EqualFunc(rt.offer.Tools, offer.Tools, func(a, b tools.Tool) bool {
		return a.Name == b.Name && a.Description == b.Description && bytes.Equal(a.InputSchema, b.InputSchema)
	})
}

// cause turns an error of the connection into the error of the call: an error after the process exited says so, with
// its exit status when it has one, and an error the runtime answered carries its text.
func (rt *runtime) cause(err error) error {
	select {
	case <-rt.conn.Done():
		if exited := errors.Join(rt.proc.Kill(), rt.proc.Err()); exited != nil {
			return fmt.Errorf("the engine exited: %w", exited)
		}
		return errors.New("the engine exited")
	default:
	}
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) {
		if len(reqErr.Data) > 0 {
			return fmt.Errorf("%s: %s", reqErr.Message, reqErr.Data)
		}
		return errors.New(reqErr.Message)
	}
	return err
}

// hasCode reports whether err is an answer of the runtime with the JSON-RPC error code.
func hasCode(err error, code int) bool {
	var reqErr *acp.RequestError
	return errors.As(err, &reqErr) && reqErr.Code == code
}

// mcpServers returns the MCP servers of a session request: Duq's at mcpURL, which the runtime presents authorization
// to, or none without an address.
func mcpServers(mcpURL, authorization string) []acp.McpServer {
	if mcpURL == "" {
		return []acp.McpServer{}
	}
	return []acp.McpServer{{
		Http: &acp.McpServerHttpInline{
			Name:    mcpbridge.ServerName,
			Type:    "http",
			Url:     mcpURL,
			Headers: []acp.HttpHeader{{Name: "Authorization", Value: authorization}},
		},
	}}
}

// sessionMeta returns the _meta of a session request: with Duq's MCP server at mcpURL, it asks the runtime to give
// the model the server's tools whole, each with its description and schema, rather than their names only.
func sessionMeta(mcpURL string) (acp.Meta, error) {
	meta := acp.Meta{}
	if mcpURL == "" {
		return meta, nil
	}
	if err := meta.Set("antigravity", map[string][]string{"eagerMcpServers": {mcpbridge.ServerName}}); err != nil {
		return nil, err
	}
	return meta, nil
}

// open returns the session to prompt in and whether it is fresh, that is, holds none of the earlier messages: the
// named session when this process has it or can load it, otherwise a new one.
func (rt *runtime) open(ctx context.Context, session string) (string, bool, error) {
	if session != "" && rt.sessions[session] {
		return session, false, nil
	}
	servers := mcpServers(rt.offer.URL, rt.offer.Authorization)
	meta, err := sessionMeta(rt.offer.URL)
	if err != nil {
		return "", false, err
	}
	if session != "" {
		_, err = rt.conn.LoadSession(ctx, acp.LoadSessionRequest{
			Meta:       meta,
			SessionId:  acp.SessionId(session),
			Cwd:        rt.cfg.Place.Dir,
			McpServers: servers,
		})
		switch {
		case err == nil:
			return session, false, rt.setModel(ctx, session)
		case !hasCode(err, sessionNotFound):
			return "", false, err
		}
	}
	resp, err := rt.conn.NewSession(ctx, acp.NewSessionRequest{Meta: meta, Cwd: rt.cfg.Place.Dir, McpServers: servers})
	if err != nil {
		return "", false, err
	}
	return string(resp.SessionId), true, rt.setModel(ctx, string(resp.SessionId))
}

// setModel sets the model of a session the process has just opened and records the session as open.
func (rt *runtime) setModel(ctx context.Context, session string) error {
	if _, err := rt.conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: acp.SessionId(session),
		ConfigId:  "model",
		Value:     acp.SessionConfigValueId(rt.cfg.Model),
	}}); err != nil {
		return err
	}
	rt.sessions[session] = true
	return nil
}

// prompt sends the blocks into the session and returns the call, with what the runtime sent during it, and the
// runtime's response that ended it; watch, when set, gets the message as it is written.
func (rt *runtime) prompt(ctx context.Context, session string, blocks []acp.ContentBlock, watch func(dialog.Message)) (*call, acp.PromptResponse, error) {
	c := &call{session: acp.SessionId(session), watch: watch}
	rt.mu.Lock()
	rt.call = c
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.call = nil
		rt.mu.Unlock()
	}()
	// Once the call is no longer the running prompt, no update reaches it.
	resp, err := rt.conn.Prompt(ctx, acp.PromptRequest{SessionId: c.session, Prompt: blocks})
	return c, resp, err
}

// answer returns the answer of the call that the runtime ended with resp.
func (c *call) answer(resp acp.PromptResponse) (process.Answer, error) {
	switch {
	case resp.StopReason == acp.StopReasonMaxTokens:
		return process.Answer{}, engine.ErrCutOff
	case resp.StopReason == acp.StopReasonRefusal:
		return process.Answer{}, engine.ErrRefused
	case c.text.Len() == 0 && c.rejected:
		return process.Answer{}, engine.ErrToolRejected
	case resp.Usage == nil:
		return process.Answer{}, fmt.Errorf("the Antigravity CLI failed: %s", strings.TrimSpace(c.lastChunk))
	}
	return process.Answer{Reasoning: c.thought.String(), Text: c.text.String(), Usage: usage(resp.Usage)}, nil
}

// usage returns the usage of a call: the runtime's input tokens leave out what it read from and wrote to its cache,
// so the input is the three together; the cache count is its cache read tokens. A count it did not report is zero.
func usage(u *acp.Usage) dialog.Usage {
	got := dialog.Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
	if u.CachedReadTokens != nil {
		got.CacheReadInputTokens = *u.CachedReadTokens
	}
	if u.CachedWriteTokens != nil {
		got.InputTokens += *u.CachedWriteTokens
	}
	got.InputTokens += got.CacheReadInputTokens
	return got
}

// SessionUpdate collects the thought and text chunks of the running prompt and reports the message after each; every
// other update is dropped.
func (rt *runtime) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	c := rt.call
	if c == nil || c.session != params.SessionId {
		return nil
	}
	u := params.Update
	switch {
	case u.AgentThoughtChunk != nil && u.AgentThoughtChunk.Content.Text != nil:
		c.thought.WriteString(u.AgentThoughtChunk.Content.Text.Text)
	case u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil:
		c.lastChunk = u.AgentMessageChunk.Content.Text.Text
		c.text.WriteString(c.lastChunk)
	default:
		return nil
	}
	if c.watch != nil {
		c.watch(c.message())
	}
	return nil
}

// RequestPermission allows only offered tools originating from Duq's MCP server and rejects every other tool (A-12),
// logging the name of the call it rejects.
func (rt *runtime) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	allowed := false
	rt.mu.Lock()
	if c := rt.call; c != nil && c.session == params.SessionId {
		allowed = allowsTool(rt.offer.Tools, params.ToolCall)
		if !allowed {
			c.rejected = true
		}
	}
	rt.mu.Unlock()
	if allowed {
		return selectOption(params.Options, acp.PermissionOptionKindAllowOnce)
	}
	name, _ := params.ToolCall.Name.Value()
	rt.cfg.Log.Warn("tool rejected", "tool", name)
	return selectOption(params.Options, acp.PermissionOptionKindRejectOnce)
}

// allowsTool reports whether the tool call is of a tool offered by Duq's MCP server: the runtime's call_mcp_tool that
// names the server and the tool in its input, or a call whose name is the tool's behind a prefix of the server.
func allowsTool(offered []tools.Tool, tc acp.ToolCallUpdate) bool {
	name, ok := tc.Name.Value()
	if !ok {
		return false
	}
	if name == "call_mcp_tool" {
		name, ok = calledTool(tc)
	} else {
		name, ok = unprefixed(name)
	}
	return ok && slices.ContainsFunc(offered, func(t tools.Tool) bool { return t.Name == name })
}

// calledTool returns the tool the input of the runtime's call_mcp_tool names, and whether it names it of Duq's server.
func calledTool(tc acp.ToolCallUpdate) (string, bool) {
	raw, ok := tc.RawInput.Value()
	if !ok || len(raw) == 0 {
		return "", false
	}
	var in struct {
		ServerName string `json:"ServerName"`
		ToolName   string `json:"ToolName"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", false
	}
	return in.ToolName, in.ServerName == mcpbridge.ServerName
}

// unprefixed returns the name of a tool behind a prefix the runtime gives the tools of Duq's server, and whether the
// name has one.
func unprefixed(name string) (string, bool) {
	for _, prefix := range []string{mcpbridge.ToolPrefix, "mcp_" + mcpbridge.ServerName + "_", mcpbridge.ServerName + "/"} {
		if tool, ok := strings.CutPrefix(name, prefix); ok {
			return tool, true
		}
	}
	return "", false
}

// selectOption answers a permission request with its option of the kind.
func selectOption(options []acp.PermissionOption, kind acp.PermissionOptionKind) (acp.RequestPermissionResponse, error) {
	for _, option := range options {
		if option.Kind == kind {
			return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(option.OptionId)}, nil
		}
	}
	return acp.RequestPermissionResponse{}, acp.NewInvalidParams(map[string]any{"error": "no option of kind " + string(kind)})
}

// errNoCapability answers the client methods this adapter declares no capability for.
var errNoCapability = errors.New("the client offers no such capability")

func (rt *runtime) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, errNoCapability
}

func (rt *runtime) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, errNoCapability
}

func (rt *runtime) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errNoCapability
}

func (rt *runtime) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errNoCapability
}

func (rt *runtime) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errNoCapability
}

func (rt *runtime) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errNoCapability
}

func (rt *runtime) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errNoCapability
}

func (rt *runtime) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, errNoCapability
}

func (rt *runtime) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return errNoCapability
}
