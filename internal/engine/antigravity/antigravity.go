// Package antigravity is the engine adapter of the Antigravity CLI: one child process "<runtime> acp", spoken to with the
// Agent Client Protocol. The runtime's sessions are a cache of the context: a session the runtime does not have is
// built again from the context of the call.
package antigravity

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// settingsDir is the name the runtime keeps this adapter's settings under.
const settingsDir = "duq"

// agentName is the name of the agent file that replaces the runtime's own agent.
const agentName = "duq"

// settings make the runtime ask permission for every tool that remains.
const settings = `{"toolPermission":"strict"}`

// agentHeader is the agent file before the system text: no built-in tools, no MCP servers.
const agentHeader = `---
name: "duq"
description: "Duq"
mainAgent: true
subagent: false
inheritMcp: false
tools: []
mcpServers: []
---
# Instructions
`

// sessionNotFound is the JSON-RPC error code of the runtime for a session it does not have.
const sessionNotFound = -32002

// authenticationRequired is the JSON-RPC error code of the runtime for a session request while it is signed out.
const authenticationRequired = -32000

// The texts of these errors are shown to the owner as sentences, so they end with a period.
var (
	errToolRejected = errors.New("the model tried to use a tool; tools are not available yet.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	errClosed       = errors.New("the engine is closed")
)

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
	call, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	reply, err := e.step(call, req)
	if err != nil && call.Err() != nil && ctx.Err() == nil {
		return engine.Reply{}, errors.Join(engine.ErrTimeout, e.stop())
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
	reply, err := rt.prompt(ctx, session, blocks(engine.Prompt(req, fresh)), req.Watch, mcp.tools, e.takeParts)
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
		b, err := mcpbridge.New()
		if err != nil {
			return mcpConfig{}, err
		}
		e.bridge = b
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

func agentFile(system, mcpURL, mcpToken string) string {
	if mcpURL == "" {
		return agentHeader + system
	}
	return fmt.Sprintf(`---
name: "duq"
description: "Duq"
mainAgent: true
subagent: false
inheritMcp: true
tools: []
mcpServers:
  - name: %q
    url: %q
    headers:
      Authorization: %q
---
# Instructions
%s`, mcpbridge.ServerName, mcpURL, "Bearer "+mcpToken, system)
}

// writeFiles replaces the settings file and the agent file the runtime reads.
func writeFiles(dir, system, mcpURL, mcpToken string) error {
	settingsPath := filepath.Join(dir, ".gemini", "antigravity-cli", settingsDir, "settings.json")
	agentPath := filepath.Join(dir, ".gemini", "config", "agents", agentName+".md")
	for path, content := range map[string]string{settingsPath: settings, agentPath: agentFile(system, mcpURL, mcpToken)} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// blocks returns the prompt of a call as text blocks.
func blocks(prompt []string) []acp.ContentBlock {
	out := make([]acp.ContentBlock, 0, len(prompt))
	for _, text := range prompt {
		out = append(out, acp.TextBlock(text))
	}
	return out
}
