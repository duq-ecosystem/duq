// Package antigravity is the engine adapter of the Antigravity CLI: one child process "<runtime> acp", spoken to with the
// Agent Client Protocol. The runtime's sessions are a cache of the context: a session the runtime does not have is
// built again from the context of the call.
package antigravity

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// settingsDir is the name the runtime keeps this adapter's settings under.
const settingsDir = "duq"

// agentName is the name of the agent file that replaces the runtime's own agent.
const agentName = "duq"

// settings make the runtime ask permission for every tool that remains.
const settings = `{"toolPermission":"strict"}`

// agentTemplate is the agent file: no built-in tools, and no MCP server but Duq's when it has an address. Its values are
// JSON strings, which YAML reads as they are.
const agentTemplate = `---
name: {{json .Name}}
description: "Duq"
mainAgent: true
subagent: false
inheritMcp: {{if .URL}}true{{else}}false{{end}}
tools: []
{{- if .URL}}
mcpServers:
  - name: {{json .Server}}
    url: {{json .URL}}
    headers:
      Authorization: {{json .Authorization}}
{{- else}}
mcpServers: []
{{- end}}
---
# Instructions
{{.System}}`

// sessionNotFound is the JSON-RPC error code of the runtime for a session it does not have.
const sessionNotFound = -32002

// authenticationRequired is the JSON-RPC error code of the runtime for a session request while it is signed out.
const authenticationRequired = -32000

// errClosed is the error of a step on a closed engine.
var errClosed = errors.New("the engine is closed")

// Adapter returns the adapter of the Antigravity CLI. The vendor's installer puts the executable at ~/.local/bin/agy.
func Adapter() engine.Adapter {
	return engine.Adapter{
		New:      New,
		Login:    Login,
		SignedIn: SignedIn,
		Runtime:  true,
		Setup: engine.Setup{
			Description: "Google Antigravity CLI, your Google account",
			Install:     "curl -fsSL https://antigravity.google/cli/install.sh | bash",
			Executable:  ".local/bin/agy",
		},
	}
}

// Engine runs calls on the Antigravity CLI.
type Engine struct {
	cfg    engine.Config
	rt     *runtime
	bridge *mcpbridge.Bridge
	closed bool
}

type mcpConfig struct {
	url   string
	token string
	tools map[string]bool
	// digest is the toolsDigest of the offered tools.
	digest string
}

// New returns the engine. The runtime starts with the first call.
func New(cfg engine.Config) (engine.Engine, error) {
	return &Engine{cfg: cfg}, nil
}

// SignedIn runs "<runtime> login --status" with the environment and directory the engine runs it with: the exit
// status 0 means signed in, 1 signed out, and any other is an error.
func SignedIn(ctx context.Context, cfg engine.Config) (bool, error) {
	err := command(ctx, cfg, "login", "--status").Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		return false, nil
	default:
		return false, err
	}
}

// command returns the runtime's command with args, in the engine's directory, with the engine's environment and
// none of this process's.
func command(ctx context.Context, cfg engine.Config, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, cfg.Command, args...) //nolint:gosec // G204: the runtime's command is the adapter's configuration.
	cmd.Dir = cfg.Dir
	cmd.Env = []string{
		"HOME=" + cfg.Dir,
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1",
		"AGY_CLI_AUTO_COMPACT_OVERRIDE=100%",
	}
	return cmd
}

// Step gives the context to the runtime in the session of the request, or in a session built from the context. A call
// that outlasts the time limit stops the runtime, so that the next call starts another.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	reply, err := engine.Timed(ctx, e.cfg.Timeout, func(ctx context.Context) (engine.Reply, error) { return e.step(ctx, req) })
	if errors.Is(err, engine.ErrTimeout) {
		return engine.Reply{}, errors.Join(err, e.stop())
	}
	return reply, err
}

// step runs a call without its time limit.
func (e *Engine) step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	mcp, err := e.prepareTools(ctx, req.Tools)
	if err != nil {
		return engine.Reply{}, err
	}
	defer e.takeParts()
	rt, err := e.runtime(ctx, req.System, mcp)
	if err != nil {
		return engine.Reply{}, err
	}
	session, fresh, err := rt.open(ctx, req.Session)
	if hasCode(err, authenticationRequired) {
		// The runtime reads the sign-in when it starts, so the next step starts another one.
		return engine.Reply{}, errors.Join(engine.ErrSignedOut, e.stop())
	}
	if err != nil {
		return engine.Reply{}, rt.cause(err)
	}
	c, resp, err := rt.prompt(ctx, session, blocks(transcript.Prompt(req, fresh)), req.Watch, mcp.tools)
	if err != nil {
		return engine.Reply{}, rt.cause(err)
	}
	parts := e.takeParts()
	if e.bridge != nil && e.bridge.Err() != nil {
		return engine.Reply{}, e.bridge.Err()
	}
	reply, err := c.reply(resp, parts)
	if err != nil {
		return engine.Reply{}, rt.cause(err)
	}
	reply.Session = session
	return reply, nil
}

func (e *Engine) prepareTools(ctx context.Context, provider tools.Provider) (mcpConfig, error) {
	if provider == nil {
		return mcpConfig{}, nil
	}
	if e.bridge == nil {
		e.bridge = mcpbridge.New()
	}
	listed, err := e.bridge.SetStep(ctx, provider)
	if err != nil {
		return mcpConfig{}, err
	}
	if len(listed) == 0 {
		return mcpConfig{}, nil
	}
	url, err := e.bridge.Listen(ctx)
	if err != nil {
		return mcpConfig{}, err
	}
	names := make(map[string]bool, len(listed))
	for _, tl := range listed {
		names[tl.Name] = true
	}
	return mcpConfig{url: url, token: e.bridge.Token(), tools: names, digest: toolsDigest(listed)}, nil
}

func (e *Engine) takeParts() []dialog.Part {
	if e.bridge == nil {
		return nil
	}
	return e.bridge.TakeParts()
}

// Close stops the runtime process and the MCP bridge.
func (e *Engine) Close() error {
	e.closed = true
	rtErr := e.stop()
	var bridgeErr error
	if e.bridge != nil {
		b := e.bridge
		e.bridge = nil
		bridgeErr = b.Close()
	}
	return errors.Join(rtErr, bridgeErr)
}

// stop stops the runtime process, if there is one.
func (e *Engine) stop() error {
	if e.rt == nil {
		return nil
	}
	rt := e.rt
	e.rt = nil
	return rt.stop()
}

// runtime returns the running runtime process, starting one when there is none, the last one has exited, or it was
// started with another system text, MCP bridge address or offered tools.
func (e *Engine) runtime(ctx context.Context, system string, mcp mcpConfig) (*runtime, error) {
	if e.closed {
		return nil, errClosed
	}
	if e.rt != nil && e.rt.running() && e.rt.serves(system, mcp) {
		return e.rt, nil
	}
	if err := e.stop(); err != nil {
		return nil, err
	}
	if err := writeFiles(e.cfg.Dir, system, mcp.url, mcp.token); err != nil {
		return nil, err
	}
	rt, err := start(ctx, e.cfg, system, mcp)
	if err != nil {
		return nil, err
	}
	e.rt = rt
	return rt, nil
}

// toolsDigest returns the hex SHA-256 over the name, description and input schema of each tool, in the order given.
func toolsDigest(listed []tools.Tool) string {
	h := sha256.New()
	for _, tl := range listed {
		for _, field := range []string{tl.Name, tl.Description, string(tl.InputSchema)} {
			// Each field is preceded by its length, so that no two lists of tools give the same bytes.
			h.Write(binary.BigEndian.AppendUint64(nil, uint64(len(field))))
			h.Write([]byte(field))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// agentFile returns the agent file that replaces the runtime's own agent, with the system text and Duq's MCP server at
// mcpURL, when it is not empty.
func agentFile(system, mcpURL, mcpToken string) (string, error) {
	tmpl, err := template.New("agent").Funcs(template.FuncMap{"json": func(v string) (string, error) {
		quoted, err := json.Marshal(v)
		return string(quoted), err
	}}).Parse(agentTemplate)
	if err != nil {
		return "", err
	}
	var file strings.Builder
	err = tmpl.Execute(&file, map[string]string{
		"Name": agentName, "Server": mcpbridge.ServerName, "URL": mcpURL, "Authorization": "Bearer " + mcpToken, "System": system,
	})
	return file.String(), err
}

// writeFiles replaces the settings file and the agent file the runtime reads.
func writeFiles(dir, system, mcpURL, mcpToken string) error {
	settingsPath := filepath.Join(dir, ".gemini", "antigravity-cli", settingsDir, "settings.json")
	agentPath := filepath.Join(dir, ".gemini", "config", "agents", agentName+".md")
	agent, err := agentFile(system, mcpURL, mcpToken)
	if err != nil {
		return err
	}
	return errors.Join(engine.WritePrivate(settingsPath, []byte(settings)), engine.WritePrivate(agentPath, []byte(agent)))
}

// blocks returns the prompt of a call as text blocks.
func blocks(prompt []string) []acp.ContentBlock {
	out := make([]acp.ContentBlock, 0, len(prompt))
	for _, text := range prompt {
		out = append(out, acp.TextBlock(text))
	}
	return out
}
