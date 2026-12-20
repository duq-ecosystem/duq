package antigravity

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
)

// runtime is one process of the runtime and the connection to it.
type runtime struct {
	cfg      engine.Config
	system   string
	mcpURL   string
	mcpToken string
	// toolsDigest is the digest of the tools offered when the process started.
	toolsDigest string
	cmd         *exec.Cmd
	conn        *acp.ClientSideConnection
	// exited is closed once the process has exited; waitErr then holds its exit status.
	exited  chan struct{}
	waitErr error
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
	// tools holds the offered Duq MCP tool names for this step, nil when no tools are active.
	tools map[string]bool
	// lastChunk is the text of the latest message chunk. When the runtime's model request fails, the runtime writes
	// what failed as one message chunk and ends the prompt without usage.
	lastChunk string
	// watch, when set, gets the model's message after every chunk.
	watch func(dialog.Message)
}

// message returns the model's message as it stands: a reasoning part when it thought, then a text part when it wrote
// any.
func (c *call) message() dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if c.thought.Len() > 0 {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: c.thought.String()})
	}
	if c.text.Len() > 0 {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: c.text.String()})
	}
	return m
}

// start starts the process with the agent file of system already written, and initializes the connection. The
// process outlives ctx: it stops with stop.
func start(ctx context.Context, cfg engine.Config, system string, mcp mcpConfig) (*runtime, error) {
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stdoutW.Close())
	}
	cmd := command(context.Background(), cfg, //nolint:contextcheck // the process outlives ctx: it stops with stop.
		"acp", "--cli_dir_name="+settingsDir, "--agent", agentName, "--include-default-customizations=false")
	cmd.Stdout = stdoutW
	cmd.Stderr = stderrW
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	// The child holds its own copies of the write ends; the reads end when it exits.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	rt := &runtime{
		cfg: cfg, system: system, mcpURL: mcp.url, mcpToken: mcp.token, toolsDigest: mcp.digest,
		cmd: cmd, exited: make(chan struct{}), sessions: map[string]bool{},
	}
	rt.conn = acp.NewClientSideConnection(rt, stdin, stdoutR)
	rt.conn.SetLogger(cfg.Log)
	go rt.logStderr(stderrR)
	go func() {
		rt.waitErr = cmd.Wait()
		close(rt.exited)
	}()
	if _, err := rt.conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		return nil, errors.Join(rt.cause(err), rt.stop())
	}
	return rt, nil
}

// logStderr writes every line the process writes to its standard error to the log.
func (rt *runtime) logStderr(stderr *os.File) {
	lines := bufio.NewScanner(stderr)
	for lines.Scan() {
		rt.cfg.Log.Info("engine stderr", "line", lines.Text())
	}
	if err := errors.Join(lines.Err(), stderr.Close()); err != nil {
		rt.cfg.Log.Error("engine stderr", "error", err)
	}
}

// serves reports whether the process was started for the system text and the MCP bridge's address and offered tools,
// so that it is kept for a call of them.
func (rt *runtime) serves(system string, mcp mcpConfig) bool {
	return rt.system == system && rt.mcpURL == mcp.url && rt.toolsDigest == mcp.digest
}

// running reports whether the process has not exited.
func (rt *runtime) running() bool {
	select {
	case <-rt.exited:
		return false
	default:
		return true
	}
}

// stop kills the process and waits until it has exited.
func (rt *runtime) stop() error {
	if !rt.running() {
		return nil
	}
	if err := rt.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	<-rt.exited
	return nil
}

// cause turns an error of the connection into the error of the call: an error after the process exited carries its
// exit status, and an error the runtime answered carries its text.
func (rt *runtime) cause(err error) error {
	select {
	case <-rt.conn.Done():
		<-rt.exited
		return fmt.Errorf("the engine exited: %w", rt.waitErr)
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

func mcpServers(mcpURL, mcpToken string) []acp.McpServer {
	if mcpURL == "" {
		return []acp.McpServer{}
	}
	return []acp.McpServer{{
		Http: &acp.McpServerHttpInline{
			Name:    mcpbridge.ServerName,
			Type:    "http",
			Url:     mcpURL,
			Headers: []acp.HttpHeader{{Name: "Authorization", Value: "Bearer " + mcpToken}},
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
	servers := mcpServers(rt.mcpURL, rt.mcpToken)
	meta, err := sessionMeta(rt.mcpURL)
	if err != nil {
		return "", false, err
	}
	if session != "" {
		_, err = rt.conn.LoadSession(ctx, acp.LoadSessionRequest{
			Meta:       meta,
			SessionId:  acp.SessionId(session),
			Cwd:        rt.cfg.Dir,
			McpServers: servers,
		})
		switch {
		case err == nil:
			return session, false, rt.setModel(ctx, session)
		case !hasCode(err, sessionNotFound):
			return "", false, err
		}
	}
	resp, err := rt.conn.NewSession(ctx, acp.NewSessionRequest{Meta: meta, Cwd: rt.cfg.Dir, McpServers: servers})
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

// prompt sends the blocks into the session and returns the model's message and the usage of the call; watch, when set,
// gets the message as it is written.
func (rt *runtime) prompt(
	ctx context.Context,
	session string,
	blocks []acp.ContentBlock,
	watch func(dialog.Message),
	toolNames map[string]bool,
	takeParts func() []dialog.Part,
) (engine.Reply, error) {
	c := &call{session: acp.SessionId(session), watch: watch, tools: toolNames}
	rt.mu.Lock()
	rt.call = c
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.call = nil
		rt.mu.Unlock()
	}()
	resp, err := rt.conn.Prompt(ctx, acp.PromptRequest{SessionId: c.session, Prompt: blocks})
	if err != nil {
		return engine.Reply{}, err
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return c.reply(resp, takeParts())
}

// reply returns the outcome of the call that the runtime ended with resp, inserting toolParts between reasoning and text.
func (c *call) reply(resp acp.PromptResponse, toolParts []dialog.Part) (engine.Reply, error) {
	switch {
	case resp.StopReason == acp.StopReasonMaxTokens:
		return engine.Reply{}, engine.ErrCutOff
	case resp.StopReason == acp.StopReasonRefusal:
		return engine.Reply{}, engine.ErrRefused
	case c.text.Len() == 0 && c.rejected:
		return engine.Reply{}, engine.ErrToolRejected
	case c.text.Len() == 0:
		return engine.Reply{}, engine.ErrNoText
	case resp.Usage == nil:
		return engine.Reply{}, fmt.Errorf("the Antigravity CLI failed: %s", strings.TrimSpace(c.lastChunk))
	}
	m := dialog.Message{Role: dialog.Assistant}
	if c.thought.Len() > 0 {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: c.thought.String()})
	}
	m.Parts = append(m.Parts, toolParts...)
	if c.text.Len() > 0 {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: c.text.String()})
	}
	return engine.Reply{Message: m, Usage: usage(resp.Usage)}, nil
}

// usage returns the usage of a call as the runtime reported it: the cache count is its cache read tokens, zero when it
// reported none. The protocol does not say whether the input tokens include them, so both are passed on as reported.
func usage(u *acp.Usage) dialog.Usage {
	got := dialog.Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
	if u.CachedReadTokens != nil {
		got.CacheReadInputTokens = *u.CachedReadTokens
	}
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

// RequestPermission allows only offered tools originating from Duq's MCP server and rejects every other tool (A-12).
func (rt *runtime) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	allowed := false
	rt.mu.Lock()
	if c := rt.call; c != nil && c.session == params.SessionId {
		allowed = allowsTool(c.tools, params.ToolCall)
		if !allowed {
			c.rejected = true
		}
	}
	rt.mu.Unlock()
	if allowed {
		return selectOption(params.Options, acp.PermissionOptionKindAllowOnce, "no option of kind allow_once")
	}
	return selectOption(params.Options, acp.PermissionOptionKindRejectOnce, "no option of kind reject_once")
}

func allowsTool(offered map[string]bool, tc acp.ToolCallUpdate) bool {
	if len(offered) == 0 {
		return false
	}
	name, ok := tc.Name.Value()
	if !ok {
		return false
	}
	if name == "call_mcp_tool" {
		raw, ok := tc.RawInput.Value()
		if !ok || len(raw) == 0 {
			return false
		}
		var in struct {
			ServerName string `json:"ServerName"`
			ToolName   string `json:"ToolName"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return false
		}
		return in.ServerName == mcpbridge.ServerName && offered[in.ToolName]
	}
	for _, prefix := range []string{
		"mcp__" + mcpbridge.ServerName + "__",
		"mcp_" + mcpbridge.ServerName + "_",
		mcpbridge.ServerName + "/",
	} {
		if toolName, ok := strings.CutPrefix(name, prefix); ok {
			return offered[toolName]
		}
	}
	return false
}

func selectOption(options []acp.PermissionOption, kind acp.PermissionOptionKind, missing string) (acp.RequestPermissionResponse, error) {
	for _, option := range options {
		if option.Kind == kind {
			return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(option.OptionId)}, nil
		}
	}
	return acp.RequestPermissionResponse{}, acp.NewInvalidParams(map[string]any{"error": missing})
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
