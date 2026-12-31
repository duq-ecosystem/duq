// Package claude is the engine adapter of the Claude Code CLI: one child process "<CLI> -p", kept between steps and
// spoken to with its stream-json protocol, as the vendor's Agent SDKs do. The CLI's sessions are a cache of the
// context: a session the CLI does not have is built again from the context of the call. Its sign-in is the
// subscription token "<CLI> setup-token" prints, which the owner gives Duq's question, kept in Config.Credentials.
package claude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
)

var (
	errLimit = errors.New("the Claude subscription's usage limit is reached.")
	// errTokenRefused is the outcome of a call whose token the CLI refused.
	errTokenRefused = errors.New("the Claude CLI refused the token")
	// errSessionLost is the outcome of a call in a session the CLI does not have.
	errSessionLost = errors.New("the Claude CLI has no such session")
)

// text returns the bytes of the text the CLI gives the model for the context of the request: the system text and the
// user message that builds a new session.
func text(req engine.Request) int {
	return len(req.System) + len(transcript.Prompt(req, true))
}

// Adapter returns the adapter of the Claude Code CLI. The vendor's installer puts the executable at
// ~/.local/bin/claude.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New:                New,
		Text:               text,
		RequestBytes:       adapter.Window.RequestBytes,
		RuntimeSignIn:      RuntimeSignIn,
		RuntimeSignInSteps: runtimeSignInSteps(),
		Login:              Login,
		SignedIn:           SignedIn,
		Credentials:        true,
		Runtime:            true,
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

// Engine runs calls on the Claude Code CLI.
type Engine struct {
	*process.Kept[*cli]
}

// New returns the engine. The CLI starts with the first call.
func New(cfg adapter.Config) engine.Engine {
	return newEngine(cfg, mcpbridge.Loopback(cfg.Listen))
}

// resultBytes is the most bytes of a tool's result the CLI is sure to give the model whole: it keeps one of more than
// 25,000 tokens, or of more than 50,000 characters, in a file, which the model has no tool to open, and a token is at
// least one byte.
const resultBytes = 25_000

// newEngine returns the engine of the configuration whose bridge listen serves.
func newEngine(cfg adapter.Config, listen mcpbridge.Listen) *Engine {
	return &Engine{Kept: process.NewKept[*cli](cfg, listen, resultBytes)}
}

// Step gives the context to the CLI, with the kept token, in the session of the request, or in a session built from
// the context. A token the CLI refuses is removed, so that the engine is signed out.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	token, err := e.Config.KeptSecret(ctx)
	if err != nil {
		return engine.Reply{}, err
	}
	reply, err := e.timed(ctx, req, token)
	if errors.Is(err, errTokenRefused) {
		return engine.Reply{Usage: reply.Usage}, errors.Join(engine.ErrSignedOut, e.Config.Credentials.Remove(ctx))
	}
	return reply, err
}

// timed runs a call with the token within the time limit, with the tools of the offer, giving written what the model
// writes. A session the CLI does not have is replaced once by a new session that is given the whole context: the
// session is a cache of the context.
func (e *Engine) timed(ctx context.Context, req engine.Request, token string) (engine.Reply, error) {
	return e.Run(ctx, req, func(ctx context.Context, offer mcpbridge.Offer, written *step.Written) (process.Answer, error) {
		want := run{system: req.System, session: req.Session, tools: offer.URL != ""}
		p, err := e.running(want, token, offer) //nolint:contextcheck // the process outlives the call: it stops with Stop or Close.
		if err != nil {
			return process.Answer{}, err
		}
		answer, err := e.call(ctx, p, req, want.session == "", written)
		if !errors.Is(err, errSessionLost) {
			return answer, err
		}
		prior := answer.Usage
		want.session = ""
		if p, err = e.running(want, token, offer); err != nil { //nolint:contextcheck // the process outlives the call: it stops with Stop or Close.
			return process.Answer{Usage: prior}, err
		}
		retry, err := e.call(ctx, p, req, true, written)
		retry.Usage = prior.Add(retry.Usage)
		return retry, err
	})
}

// running returns the running process of want, or starts another with the token and the tools of the offer: in the
// session of want when it names one, in a new session when it does not.
func (e *Engine) running(want run, token string, offer mcpbridge.Offer) (*cli, error) {
	return e.Running(func(p *cli) bool { return p.run == want }, func() (*cli, error) { return e.start(token, want, offer) })
}

// call gives the process the context of the request, for a fresh session or the one that holds the earlier messages, as
// one user message, and once the CLI has taken it, the messages that join the step. It gives written what the model
// writes, and returns the answer of the result after which the CLI has taken every message. The process of a call whose
// context has ended is killed; an error of the kill is logged.
func (e *Engine) call(ctx context.Context, p *cli, req engine.Request, fresh bool, written *step.Written) (process.Answer, error) {
	defer context.AfterFunc(ctx, func() {
		if err := p.proc.Kill(); err != nil {
			e.Config.Log.Error("engine kill", "error", err)
		}
	})()
	// A process that has no such session may exit before it reads its input: its result is still read.
	initial := userBlocks(transcript.Prompt(req, fresh), transcript.Blobs(req))
	sent := p.sendBlocks(initial)
	joining := &joining{cli: p, messages: req.Joining, stop: make(chan struct{}), initialBlocks: len(initial)}
	defer joining.close()
	// failure is the error an assistant line named, and tracker accumulates usage across every model call in the step.
	var failure string
	var tracker usageTracker
	for {
		line, err := p.next()
		if err != nil {
			u, _ := tracker.total()
			return process.Answer{Usage: u}, errors.Join(sent, err)
		}
		taken, err := line.taken()
		if err != nil {
			u, _ := tracker.total()
			return process.Answer{Usage: u}, err
		}
		joining.taken(taken)
		line.write(written)
		tracker.record(line)
		switch {
		case line.Type == "result":
			answer, err := e.result(p, line, failure, &tracker)
			if err != nil {
				return answer, err
			}
			if joined, ended := joining.end(); ended {
				answer.Joined = joined
				return answer, nil
			}
			written.Answered()
		case line.Type == "assistant" && line.Error != "":
			failure = line.Error
		}
	}
}

// result returns the answer of the result line with the accumulated usage of the step, or the error the line or an
// assistant line named alongside any usage recorded so far.
func (e *Engine) result(p *cli, line outputLine, failure string, tracker *usageTracker) (process.Answer, error) {
	total, ok := tracker.total()
	switch {
	case line.StartupFailureReason == "resume_target_not_found":
		return process.Answer{Usage: total}, errSessionLost
	case failure == "authentication_failed":
		return process.Answer{Usage: total}, errTokenRefused
	case failure == "rate_limit":
		return process.Answer{Usage: total}, errLimit
	case line.StopReason == "max_tokens":
		return process.Answer{Usage: total}, engine.ErrCutOff
	case line.StopReason == "refusal":
		return process.Answer{Usage: total}, engine.ErrRefused
	case line.IsError:
		return process.Answer{Usage: total}, fmt.Errorf("the Claude CLI failed: %s", line.failure())
	case !ok:
		return process.Answer{Usage: total}, engine.ErrNoUsage
	}
	p.session = line.SessionID
	return process.Answer{
		Usage:   total,
		Session: line.SessionID,
	}, nil
}
