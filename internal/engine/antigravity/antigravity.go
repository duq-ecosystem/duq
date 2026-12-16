// Package antigravity is the engine adapter of the Antigravity CLI: one child process "<runtime> acp", spoken to with the
// Agent Client Protocol. The runtime's sessions are a cache of the context: a session the runtime does not have is
// built again from the context of the call.
package antigravity

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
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
	errToolRejected = errors.New("the model tried to use a tool; tools are not available yet.") //nolint:staticcheck // ST1005: a sentence for the owner.
	errNoUsage      = errors.New("the engine reported no usage.")                               //nolint:staticcheck // ST1005: a sentence for the owner.
	errClosed       = errors.New("the engine is closed")
)

// Adapter returns the adapter of the Antigravity CLI. The vendor's installer puts the executable at ~/.local/bin/agy.
func Adapter() engine.Adapter {
	return engine.Adapter{
		New:      New,
		Login:    Login,
		SignedIn: SignedIn,
		Setup: engine.Setup{
			Model:      "gemini-4-neon-high",
			Install:    "curl -fsSL https://antigravity.google/cli/install.sh | bash",
			Executable: ".local/bin/agy",
		},
	}
}

// Engine runs calls on the Antigravity CLI.
type Engine struct {
	cfg    engine.Config
	rt     *runtime
	closed bool
}

// New returns the engine. The runtime starts with the first call.
func New(cfg engine.Config) (engine.Engine, error) {
	return &Engine{cfg: cfg}, nil
}

// Login runs the sign-in of the runtime with the environment and directory the engine runs it with.
func Login(ctx context.Context, cfg engine.Config, stdio engine.Stdio) error {
	cmd := command(ctx, cfg, "login", "--no-browser")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.In, stdio.Out, stdio.Err
	return cmd.Run()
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

// command returns the runtime's command with args, in the engine's directory, with the engine's environment.
func command(ctx context.Context, cfg engine.Config, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, cfg.Command, args...)
	cmd.Dir = cfg.Dir
	cmd.Env = append(os.Environ(),
		"HOME="+cfg.Dir,
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1",
		"AGY_CLI_AUTO_COMPACT_OVERRIDE=100%",
	)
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
	rt, err := e.runtime(ctx, req.System)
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
	reply, err := rt.prompt(ctx, session, blocks(req, fresh))
	if err != nil {
		return engine.Reply{}, rt.cause(err)
	}
	reply.Session = session
	return reply, nil
}

// Close stops the runtime process.
func (e *Engine) Close() error {
	e.closed = true
	return e.stop()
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
// started with another system text.
func (e *Engine) runtime(ctx context.Context, system string) (*runtime, error) {
	if e.closed {
		return nil, errClosed
	}
	if e.rt != nil && e.rt.running() && e.rt.system == system {
		return e.rt, nil
	}
	if err := e.stop(); err != nil {
		return nil, err
	}
	if err := writeFiles(e.cfg.Dir, system); err != nil {
		return nil, err
	}
	rt, err := start(ctx, e.cfg, system)
	if err != nil {
		return nil, err
	}
	e.rt = rt
	return rt, nil
}

// writeFiles replaces the settings file and the agent file the runtime reads.
func writeFiles(dir, system string) error {
	settingsPath := filepath.Join(dir, ".gemini", "antigravity-cli", settingsDir, "settings.json")
	agentPath := filepath.Join(dir, ".gemini", "config", "agents", agentName+".md")
	for path, content := range map[string]string{settingsPath: settings, agentPath: agentHeader + system} {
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

// blocks returns the prompt of a call: one text block per message after the last model message, preceded, in a
// session that does not hold the earlier messages, by one summary block when there is a summary and one history block
// of the earlier messages when there are any.
func blocks(req engine.Request, fresh bool) []acp.ContentBlock {
	messages := req.Messages
	tail := len(messages)
	for tail > 0 && messages[tail-1].Role != dialog.Assistant {
		tail--
	}
	var out []acp.ContentBlock
	if fresh && req.Summary != "" {
		out = append(out, acp.TextBlock("<conversation_summary>\n"+req.Summary+"\n</conversation_summary>"))
	}
	if fresh && tail > 0 {
		var h strings.Builder
		h.WriteString("<conversation_history>\n")
		for _, m := range messages[:tail] {
			fmt.Fprintf(&h, "<message role=%q>%s</message>\n", m.Role, m.Text())
		}
		h.WriteString("</conversation_history>")
		out = append(out, acp.TextBlock(h.String()))
	}
	for _, m := range messages[tail:] {
		out = append(out, acp.TextBlock(m.Text()))
	}
	return out
}
