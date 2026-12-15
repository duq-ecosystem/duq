// Package agy is the engine adapter of the Antigravity CLI: one child process "agy acp", spoken to with the Agent
// Client Protocol, shared by all sessions.
package agy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// settingsDir is the name the runtime keeps this adapter's settings under, apart from the account's own.
const settingsDir = "duq"

// settings make the runtime ask permission for every tool, reading included.
const settings = `{"toolPermission":"strict"}`

// sessionNotFound is the JSON-RPC error code of the runtime for a session it does not have.
const sessionNotFound = -32002

// The texts of these errors are shown to the owner as sentences, so they end with a period.
var (
	errToolRejected = errors.New("the model tried to use a tool; tools are not available yet.") //nolint:staticcheck // ST1005: a sentence for the owner.
	errNoText       = errors.New("the engine returned no text.")                                //nolint:staticcheck // ST1005: a sentence for the owner.
)

// Engine runs turns on the Antigravity CLI.
type Engine struct {
	cfg engine.Config

	mu     sync.Mutex
	rt     *runtime
	closed bool
}

// New returns the adapter. The runtime starts with the first turn.
func New(cfg engine.Config) (engine.Engine, error) {
	return &Engine{cfg: cfg}, nil
}

// Turn runs one turn in the request's session, opening the session in the current runtime process first when it has
// not done so.
func (e *Engine) Turn(ctx context.Context, req engine.Request, emit func(engine.Event)) (string, string, error) {
	rt, err := e.runtime(ctx)
	if err != nil {
		return "", "", err
	}
	session := req.Session
	switch {
	case session == "":
		session, err = rt.newSession(ctx, req)
	case !rt.isOpen(session):
		err = rt.loadSession(ctx, session, req)
	}
	if err != nil {
		return "", "", rt.cause(err)
	}
	answer, err := rt.prompt(ctx, session, req.Text, emit)
	if err != nil {
		return session, "", rt.cause(err)
	}
	return session, answer, nil
}

// Close stops the runtime process.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	if e.rt == nil {
		return nil
	}
	rt := e.rt
	e.rt = nil
	return rt.stop()
}

// runtime returns the running runtime process, starting one when there is none or the last one has exited.
func (e *Engine) runtime(ctx context.Context) (*runtime, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, errors.New("the engine is closed")
	}
	if e.rt != nil {
		select {
		case <-e.rt.exited:
		default:
			return e.rt, nil
		}
	}
	rt, err := start(ctx, e.cfg)
	if err != nil {
		return nil, err
	}
	e.rt = rt
	return rt, nil
}

// writeSettings replaces the settings file the runtime reads under settingsDir.
func writeSettings() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".gemini", "antigravity-cli", settingsDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// runtime is one process of the runtime and the connection to it.
type runtime struct {
	cfg  engine.Config
	cmd  *exec.Cmd
	conn *acp.ClientSideConnection
	// exited is closed once the process has exited; waitErr then holds its exit status.
	exited  chan struct{}
	waitErr error

	mu sync.Mutex
	// open holds the sessions this process has created or loaded, each with the names of its tool servers.
	open map[string][]string
	// turns holds the running turn of each session. An update of a session without a running turn, such as the
	// history the runtime replays while it loads a session, is dropped.
	turns map[acp.SessionId]*turn
}

// turn is the state of one running turn.
type turn struct {
	emit     func(engine.Event)
	text     strings.Builder
	rejected bool
}

func start(ctx context.Context, cfg engine.Config) (*runtime, error) {
	if err := writeSettings(); err != nil {
		return nil, err
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stdoutW.Close())
	}
	cmd := exec.Command("agy", "acp", "--cli_dir_name="+settingsDir)
	cmd.Dir = cfg.Dir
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
		cfg:    cfg,
		cmd:    cmd,
		exited: make(chan struct{}),
		open:   map[string][]string{},
		turns:  map[acp.SessionId]*turn{},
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

// stop kills the process and waits until it has exited.
func (rt *runtime) stop() error {
	select {
	case <-rt.exited:
		return nil
	default:
	}
	if err := rt.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	<-rt.exited
	return nil
}

// cause turns an error of the connection into the error of the turn: a lost session becomes engine.ErrSessionLost,
// an error after the process exited carries its exit status, and an error the runtime answered carries its text.
func (rt *runtime) cause(err error) error {
	var reqErr *acp.RequestError
	select {
	case <-rt.conn.Done():
		<-rt.exited
		return fmt.Errorf("the engine exited: %w", rt.waitErr)
	default:
	}
	if errors.As(err, &reqErr) {
		if reqErr.Code == sessionNotFound {
			return fmt.Errorf("%w: %s", engine.ErrSessionLost, reqErr.Message)
		}
		if len(reqErr.Data) > 0 {
			return fmt.Errorf("%s: %s", reqErr.Message, reqErr.Data)
		}
		return errors.New(reqErr.Message)
	}
	return err
}

func (rt *runtime) isOpen(session string) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	_, ok := rt.open[session]
	return ok
}

func (rt *runtime) markOpen(ctx context.Context, session string, tools []engine.ToolServer) error {
	if _, err := rt.conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: acp.SessionId(session),
		ConfigId:  "model",
		Value:     acp.SessionConfigValueId(rt.cfg.Model),
	}}); err != nil {
		return err
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	names := make([]string, 0, len(tools))
	for _, server := range tools {
		names = append(names, server.Name)
	}
	rt.open[session] = names
	return nil
}

// mcpServers returns one HTTP MCP server per tool server, with the header Authorization when it has a secret.
func mcpServers(tools []engine.ToolServer) []acp.McpServer {
	servers := make([]acp.McpServer, 0, len(tools))
	for _, server := range tools {
		headers := []acp.HttpHeader{}
		if server.Secret != "" {
			headers = append(headers, acp.HttpHeader{Name: "Authorization", Value: "Bearer " + server.Secret})
		}
		servers = append(servers, acp.McpServer{Http: &acp.McpServerHttpInline{
			Type:    "http",
			Name:    server.Name,
			Url:     server.URL,
			Headers: headers,
		}})
	}
	return servers
}

// systemMeta returns the _meta that gives a session the system text, or nil for an empty one.
func systemMeta(system string) (acp.Meta, error) {
	if system == "" {
		return nil, nil
	}
	return acp.NewMeta(map[string]any{"antigravity": map[string]any{"systemPrompt": map[string]any{"append": system}}})
}

// newSession opens a session with the request's tool servers and system text.
func (rt *runtime) newSession(ctx context.Context, req engine.Request) (string, error) {
	meta, err := systemMeta(req.System)
	if err != nil {
		return "", err
	}
	resp, err := rt.conn.NewSession(ctx, acp.NewSessionRequest{Meta: meta, Cwd: rt.cfg.Dir, McpServers: mcpServers(req.Tools)})
	if err != nil {
		return "", err
	}
	session := string(resp.SessionId)
	return session, rt.markOpen(ctx, session, req.Tools)
}

// loadSession opens a session of an earlier process with the request's tool servers and system text, which replace
// those the session was opened with.
func (rt *runtime) loadSession(ctx context.Context, session string, req engine.Request) error {
	meta, err := systemMeta(req.System)
	if err != nil {
		return err
	}
	if _, err := rt.conn.LoadSession(ctx, acp.LoadSessionRequest{
		Meta:       meta,
		SessionId:  acp.SessionId(session),
		Cwd:        rt.cfg.Dir,
		McpServers: mcpServers(req.Tools),
	}); err != nil {
		return err
	}
	return rt.markOpen(ctx, session, req.Tools)
}

// prompt sends text into the session and returns the concatenated text of the answer.
func (rt *runtime) prompt(ctx context.Context, session, text string, emit func(engine.Event)) (string, error) {
	t := &turn{emit: emit}
	id := acp.SessionId(session)
	rt.mu.Lock()
	rt.turns[id] = t
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		delete(rt.turns, id)
		rt.mu.Unlock()
	}()
	if _, err := rt.conn.Prompt(ctx, acp.PromptRequest{SessionId: id, Prompt: []acp.ContentBlock{acp.TextBlock(text)}}); err != nil {
		return "", err
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	switch {
	case t.text.Len() > 0:
		return t.text.String(), nil
	case t.rejected:
		return "", errToolRejected
	default:
		return "", errNoText
	}
}

// SessionUpdate passes the thought and text chunks of a running turn on; every other update is dropped. It holds
// rt.mu while it emits, so no chunk is emitted after prompt has removed its turn.
func (rt *runtime) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	t := rt.turns[params.SessionId]
	if t == nil {
		return nil
	}
	u := params.Update
	switch {
	case u.AgentThoughtChunk != nil && u.AgentThoughtChunk.Content.Text != nil:
		t.emit(engine.Event{Kind: engine.Thought, Text: u.AgentThoughtChunk.Content.Text.Text})
	case u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil:
		chunk := u.AgentMessageChunk.Content.Text.Text
		t.text.WriteString(chunk)
		t.emit(engine.Event{Kind: engine.Text, Text: chunk})
	}
	return nil
}

// mcpToolCall is the name the runtime gives a call of a tool of an MCP server.
const mcpToolCall = "call_mcp_tool"

// readFile is the name the runtime gives a read of a file, which it makes before the model first calls a tool of an
// MCP server: the read of the tool's description.
const readFile = "read_file"

// RequestPermission allows a call of a tool of one of the session's tool servers and the read of such a tool's
// description; it rejects every other tool (A-12), marks the running turn, and logs the refused tool.
func (rt *runtime) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return acp.RequestPermissionResponse{}, err
	}
	name, _ := params.ToolCall.Name.Value()
	kind := acp.PermissionOptionKindAllowOnce
	rt.mu.Lock()
	if !allowed(params.ToolCall, rt.open[string(params.SessionId)], home) {
		kind = acp.PermissionOptionKindRejectOnce
		if t := rt.turns[params.SessionId]; t != nil {
			t.rejected = true
		}
	}
	rt.mu.Unlock()
	if kind == acp.PermissionOptionKindRejectOnce {
		rt.cfg.Log.Info("tool refused", "tool", name)
	}
	for _, option := range params.Options {
		if option.Kind == kind {
			return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(option.OptionId)}, nil
		}
	}
	return acp.RequestPermissionResponse{}, acp.NewInvalidParams(map[string]any{"error": "no option of kind " + string(kind)})
}

// allowed reports whether call is a call of a tool of a server named in servers, or the read of a file directly
// inside <home>/.gemini/antigravity-cli/mcp/<server> for such a server.
func allowed(call acp.ToolCallUpdate, servers []string, home string) bool {
	name, ok := call.Name.Value()
	if !ok {
		return false
	}
	raw, ok := call.RawInput.Value()
	if !ok {
		return false
	}
	var input struct {
		ServerName string
		Path       string
	}
	if json.Unmarshal(raw, &input) != nil {
		return false
	}
	switch name {
	case mcpToolCall:
		return slices.Contains(servers, input.ServerName)
	case readFile:
		dir := filepath.Dir(filepath.Clean(input.Path))
		return slices.ContainsFunc(servers, func(server string) bool {
			return dir == filepath.Join(home, ".gemini", "antigravity-cli", "mcp", server)
		})
	default:
		return false
	}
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
