// Package claude is the engine adapter of the Claude Code CLI: one child process "<CLI> -p", kept between steps and
// spoken to with its stream-json protocol, as the vendor's Agent SDKs do. The CLI's sessions are a cache of the
// context: a session the CLI does not have is built again from the context of the call. Its sign-in is the
// subscription token of "<CLI> setup-token", kept in Config.Credentials.
package claude

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The texts of these errors are shown to the owner as sentences, so they end with a period.
var (
	errToolRejected = errors.New("the model tried to use a tool; tools are not available yet.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	errNoResult     = errors.New("the Claude CLI exited without a result.")                     //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	errLimit        = errors.New("the Claude subscription's usage limit is reached.")           //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	errClosed       = errors.New("the engine is closed")
	// errTokenRefused is the outcome of a call whose token the CLI refused.
	errTokenRefused = errors.New("the Claude CLI refused the token")
)

// Adapter returns the adapter of the Claude Code CLI. The vendor's installer puts the executable at
// ~/.local/bin/claude.
func Adapter() engine.Adapter {
	return engine.Adapter{
		New:         New,
		Login:       Login,
		SignedIn:    SignedIn,
		Credentials: true,
		Runtime:     true,
		Setup: engine.Setup{
			Description: "Claude Code CLI, your Claude subscription",
			Install:     "curl -fsSL https://claude.ai/install.sh | bash",
			Executable:  ".local/bin/claude",
		},
	}
}

// command returns the CLI's command with args, in the directory <Dir>/claude/work, with exactly the environment the
// adapter gives the CLI; the token is part of it when it is not empty. The CLI's own directory is <Dir>/claude.
func command(ctx context.Context, cfg engine.Config, token string, args ...string) (*exec.Cmd, error) {
	work := filepath.Join(cfg.Dir, "claude", "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, cfg.Command, args...) //nolint:gosec // G204: the runtime's command is the adapter's configuration.
	cmd.Dir = work
	cmd.Env = []string{
		"HOME=" + cfg.Dir,
		"PATH=" + os.Getenv("PATH"),
		"CLAUDE_CONFIG_DIR=" + filepath.Join(cfg.Dir, "claude"),
		// The context is Duq's: the CLI neither compacts it nor adds a memory to it.
		"DISABLE_AUTO_COMPACT=1",
		"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
		// The executable is mounted from the host.
		"DISABLE_AUTOUPDATER=1",
	}
	if token != "" {
		cmd.Env = append(cmd.Env, "CLAUDE_CODE_OAUTH_TOKEN="+token)
	}
	return cmd, nil
}

// SignedIn reports whether a token is kept.
func SignedIn(ctx context.Context, cfg engine.Config) (bool, error) {
	_, ok, err := cfg.Credentials.Load(ctx)
	return ok, err
}

// check makes one step of the CLI with the token, within the time limit: the one-word prompt of a sign-in.
func check(ctx context.Context, cfg engine.Config, token string) error {
	e := &Engine{cfg: cfg}
	_, err := e.timed(ctx, engine.Request{
		System:   "Answer in one word.",
		Messages: []dialog.Message{{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "Hello"}}}},
	}, token)
	return errors.Join(err, e.Close())
}

// Engine runs calls on the Claude Code CLI.
type Engine struct {
	cfg    engine.Config
	proc   *process
	bridge *mcpbridge.Bridge
	closed bool
}

// New returns the engine. The CLI starts with the first call.
func New(cfg engine.Config) (engine.Engine, error) {
	return &Engine{cfg: cfg}, nil
}

// Step gives the context to the CLI, with the kept token, in the session of the request, or in a session built from
// the context. A token the CLI refuses is removed, so that the engine is signed out.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	token, err := e.token(ctx)
	if err != nil {
		return engine.Reply{}, err
	}
	reply, err := e.timed(ctx, req, token)
	if errors.Is(err, errTokenRefused) {
		return engine.Reply{}, errors.Join(engine.ErrSignedOut, e.cfg.Credentials.Remove(ctx))
	}
	return reply, err
}

// timed runs a call with the token within the time limit. A call that outlasts it stops the CLI, so that the next call
// starts another.
func (e *Engine) timed(ctx context.Context, req engine.Request, token string) (engine.Reply, error) {
	call, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	reply, err := e.step(call, req, token)
	if err != nil && call.Err() != nil && ctx.Err() == nil {
		return engine.Reply{}, errors.Join(engine.ErrTimeout, e.stop())
	}
	return reply, err
}

// step runs a call without its time limit. A session the CLI does not have is replaced once by a new session that is
// given the whole context: the session is a cache of the context.
func (e *Engine) step(ctx context.Context, req engine.Request, token string) (engine.Reply, error) {
	mcpConfig, hasTools, err := e.prepareTools(ctx, req.Tools)
	if err != nil {
		return engine.Reply{}, err
	}
	defer e.takeParts()
	p, fresh, err := e.process(req.System, req.Session, token, mcpConfig) //nolint:contextcheck // the process outlives the call: it stops with stop or close.
	if err != nil {
		return engine.Reply{}, err
	}
	reply, err := e.call(ctx, p, engine.Prompt(req, fresh), req.Watch, hasTools)
	if !errors.Is(err, errSessionLost) {
		return reply, err
	}
	if p, _, err = e.process(req.System, "", token, mcpConfig); err != nil { //nolint:contextcheck // the process outlives the call: it stops with stop or close.
		return engine.Reply{}, err
	}
	return e.call(ctx, p, engine.Prompt(req, true), req.Watch, hasTools)
}

func (e *Engine) prepareTools(ctx context.Context, provider tools.Provider) (string, bool, error) {
	if provider == nil {
		return "", false, nil
	}
	if e.bridge == nil {
		b, err := mcpbridge.New()
		if err != nil {
			return "", false, err
		}
		e.bridge = b
	}
	listed, err := e.bridge.SetStep(ctx, provider)
	if err != nil {
		return "", false, err
	}
	if len(listed) == 0 {
		return "", false, nil
	}
	url, err := e.bridge.Listen(ctx)
	if err != nil {
		return "", false, err
	}
	path, err := writeMCPConfig(e.cfg.Dir, url, e.bridge.Token())
	if err != nil {
		return "", false, err
	}
	return path, true, nil
}

func (e *Engine) takeParts() []dialog.Part {
	if e.bridge == nil {
		return nil
	}
	return e.bridge.TakeParts()
}

// process returns the running process of the system text, MCP config path, and session, and whether its session is
// fresh, that is, holds none of the earlier messages. Otherwise it stops the process there is and starts another with
// the token: in the session when one is named, in a new session when none is.
func (e *Engine) process(system, session, token, mcpConfig string) (*process, bool, error) {
	if e.closed {
		return nil, false, errClosed
	}
	if p := e.proc; p != nil && p.serves(system, session, mcpConfig) {
		return p, false, nil
	}
	if err := e.stop(); err != nil {
		return nil, false, err
	}
	fresh := session == ""
	if fresh {
		var err error
		if session, err = newSession(); err != nil {
			return nil, false, err
		}
	}
	p, err := start(e.cfg, token, system, session, fresh, mcpConfig)
	if err != nil {
		return nil, false, err
	}
	e.proc = p
	return p, fresh, nil
}

// token returns the kept token; without one the engine is signed out.
func (e *Engine) token(ctx context.Context) (string, error) {
	token, ok, err := e.cfg.Credentials.Load(ctx)
	if err == nil && !ok {
		err = engine.ErrSignedOut
	}
	return token, err
}

// call gives the texts to the process as one user message and returns the answer the result of the CLI names; watch,
// when set, gets the model's message as it is written.
func (e *Engine) call(ctx context.Context, p *process, texts []string, watch func(dialog.Message), hasTools bool) (engine.Reply, error) {
	defer context.AfterFunc(ctx, p.kill)()
	// A process that has no such session may exit before it reads its input: its result is still read.
	sent := p.send(texts)
	var reasoning strings.Builder
	// failure is the error an assistant line named.
	var failure string
	written := progress{watch: watch}
	for {
		line, err := p.next()
		if err != nil {
			return engine.Reply{}, errors.Join(sent, err)
		}
		written.read(line)
		if line.Type == "result" {
			return e.result(p, line, reasoning.String(), failure)
		}
		if line.Type != "assistant" {
			continue
		}
		if line.Error != "" {
			failure = line.Error
		}
		for _, block := range line.Message.Content {
			switch block.Type {
			case "thinking":
				reasoning.WriteString(block.Thinking)
			case "tool_use":
				if hasTools && strings.HasPrefix(block.Name, mcpToolPrefix) {
					continue
				}
				return engine.Reply{}, errors.Join(errToolRejected, e.stop())
			}
		}
	}
}

// result returns the answer of the result line, or the error it or an assistant line named. A refused token stops the
// process.
func (e *Engine) result(p *process, line outputLine, reasoning, failure string) (engine.Reply, error) {
	switch {
	case line.StartupFailureReason == "resume_target_not_found":
		return engine.Reply{}, errSessionLost
	case failure == "authentication_failed":
		return engine.Reply{}, errors.Join(errTokenRefused, e.stop())
	case failure == "rate_limit":
		return engine.Reply{}, errLimit
	}
	reply, err := line.outcome(reasoning, e.takeParts())
	if err == nil {
		p.session = reply.Session
	}
	return reply, err
}

// Close closes the input of the process, if there is one, waits for it to exit, and stops the MCP bridge.
func (e *Engine) Close() error {
	e.closed = true
	var procErr, bridgeErr error
	if e.proc != nil {
		p := e.proc
		e.proc = nil
		procErr = p.close()
	}
	if e.bridge != nil {
		b := e.bridge
		e.bridge = nil
		bridgeErr = b.Close()
	}
	return errors.Join(procErr, bridgeErr)
}

// stop kills the process, if there is one, and waits for it to exit.
func (e *Engine) stop() error {
	if e.proc == nil {
		return nil
	}
	p := e.proc
	e.proc = nil
	return p.stop()
}
