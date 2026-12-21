// Package claude is the engine adapter of the Claude Code CLI: one child process "<CLI> -p", kept between steps and
// spoken to with its stream-json protocol, as the vendor's Agent SDKs do. The CLI's sessions are a cache of the
// context: a session the CLI does not have is built again from the context of the call. Its sign-in is the
// subscription token of "<CLI> setup-token", kept in Config.Credentials.
package claude

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
)

var (
	errLimit = errors.New("the Claude subscription's usage limit is reached.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	// errTokenRefused is the outcome of a call whose token the CLI refused.
	errTokenRefused = errors.New("the Claude CLI refused the token")
	// errSessionLost is the outcome of a call in a session the CLI does not have.
	errSessionLost = errors.New("the Claude CLI has no such session")
)

// Adapter returns the adapter of the Claude Code CLI. The vendor's installer puts the executable at
// ~/.local/bin/claude.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New:         New,
		Login:       Login,
		SignedIn:    SignedIn,
		Credentials: true,
		Runtime:     true,
		Setup: adapter.Setup{
			Description: "Claude Code CLI, your Claude subscription",
			Install:     "curl -fsSL https://claude.ai/install.sh | bash",
			Executable:  ".local/bin/claude",
		},
	}
}

// cliDir returns the CLI's own directory, <Dir>/claude.
func cliDir(cfg adapter.Config) string { return filepath.Join(cfg.Place.Dir, "claude") }

// workDir returns the directory the CLI runs in.
func workDir(cfg adapter.Config) string { return filepath.Join(cliDir(cfg), "work") }

// command returns the CLI's command with args, in its work directory, which it creates, with exactly the environment
// the adapter gives the CLI; the token is part of it when it is not empty.
func command(ctx context.Context, cfg adapter.Config, token string, args ...string) (*exec.Cmd, error) {
	if err := os.MkdirAll(workDir(cfg), 0o700); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, cfg.Place.Command, args...) //nolint:gosec // G204: the runtime's command is the adapter's configuration.
	cmd.Dir = workDir(cfg)
	cmd.Env = []string{
		"HOME=" + cfg.Place.Dir,
		"PATH=" + cfg.Place.Path,
		"CLAUDE_CONFIG_DIR=" + cliDir(cfg),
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
func SignedIn(ctx context.Context, cfg adapter.Config) (bool, error) {
	_, ok, err := cfg.Credentials.Load(ctx)
	return ok, err
}

// check makes one step of the CLI with the token, within the time limit: the one-word prompt of a sign-in.
func check(ctx context.Context, cfg adapter.Config, token string) error {
	e := newEngine(cfg, mcpbridge.Loopback)
	_, err := e.timed(ctx, engine.Request{
		System:   "Answer in one word.",
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "Hello")},
	}, token)
	return errors.Join(err, e.Close())
}

// Engine runs calls on the Claude Code CLI.
type Engine struct {
	*process.Kept[*cli]
	cfg adapter.Config
	// spawn starts a command of the CLI: process.Start, or in a test the test's process.
	spawn func(*exec.Cmd, *slog.Logger) (*process.Process, error)
}

// New returns the engine. The CLI starts with the first call.
func New(cfg adapter.Config) (engine.Engine, error) {
	return newEngine(cfg, mcpbridge.Loopback), nil
}

// newEngine returns the engine of the configuration whose bridge listen serves.
func newEngine(cfg adapter.Config, listen mcpbridge.Listen) *Engine {
	return &Engine{Kept: process.NewKept[*cli](cfg, mcpbridge.New(cfg.Log, listen)), cfg: cfg, spawn: process.Start}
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

// timed runs a call with the token within the time limit.
func (e *Engine) timed(ctx context.Context, req engine.Request, token string) (engine.Reply, error) {
	return e.Run(ctx, req.Tools, func(ctx context.Context, offer mcpbridge.Offer) (process.Answer, error) {
		return e.step(ctx, req, token, offer)
	})
}

// step runs a call with the tools of the offer. A session the CLI does not have is replaced once by a new session that
// is given the whole context: the session is a cache of the context.
func (e *Engine) step(ctx context.Context, req engine.Request, token string, offer mcpbridge.Offer) (process.Answer, error) {
	want := run{system: req.System, session: req.Session, tools: offer.URL != ""}
	p, err := e.running(want, token, offer) //nolint:contextcheck // the process outlives the call: it stops with Stop or Close.
	if err != nil {
		return process.Answer{}, err
	}
	answer, err := e.call(ctx, p, transcript.Prompt(req, want.session == ""), req.Watch)
	if !errors.Is(err, errSessionLost) {
		return answer, err
	}
	want.session = ""
	if p, err = e.running(want, token, offer); err != nil { //nolint:contextcheck // the process outlives the call: it stops with Stop or Close.
		return process.Answer{}, err
	}
	return e.call(ctx, p, transcript.Prompt(req, true), req.Watch)
}

// running returns the running process of want, or starts another with the token and the tools of the offer: in the
// session of want when it names one, in a new session when it does not.
func (e *Engine) running(want run, token string, offer mcpbridge.Offer) (*cli, error) {
	return e.Running(func(p *cli) bool { return p.run == want }, func() (*cli, error) { return e.start(token, want, offer) })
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
func (e *Engine) call(ctx context.Context, p *cli, texts []string, watch func(dialog.Message)) (process.Answer, error) {
	defer context.AfterFunc(ctx, func() { e.kill(p) })()
	// A process that has no such session may exit before it reads its input: its result is still read.
	sent := p.send(texts)
	// failure is the error an assistant line named.
	var failure string
	written := progress{watch: watch}
	for {
		line, err := p.next()
		if err != nil {
			return process.Answer{}, errors.Join(sent, err)
		}
		written.read(line)
		if line.Type == "result" {
			return e.result(p, line, written.reasoning.String(), failure)
		}
		if line.Type != "assistant" {
			continue
		}
		if line.Error != "" {
			failure = line.Error
		}
		for _, block := range line.Message.Content {
			if block.Type == "tool_use" && (!p.tools || !strings.HasPrefix(block.Name, mcpbridge.ToolPrefix)) {
				return process.Answer{}, errors.Join(engine.ErrToolRejected, e.Stop())
			}
		}
	}
}

// kill kills the process of a call whose context has ended; an error of the kill is logged.
func (e *Engine) kill(p *cli) {
	if err := p.proc.Kill(); err != nil {
		e.cfg.Log.Error("engine kill", "error", err)
	}
}

// result returns the answer of the result line, or the error the line or an assistant line named. A refused token
// stops the process.
func (e *Engine) result(p *cli, line outputLine, reasoning, failure string) (process.Answer, error) {
	switch {
	case line.StartupFailureReason == "resume_target_not_found":
		return process.Answer{}, errSessionLost
	case failure == "authentication_failed":
		return process.Answer{}, errors.Join(errTokenRefused, e.Stop())
	case failure == "rate_limit":
		return process.Answer{}, errLimit
	}
	answer, err := line.outcome(reasoning)
	if err == nil {
		p.session = answer.Session
	}
	return answer, err
}
