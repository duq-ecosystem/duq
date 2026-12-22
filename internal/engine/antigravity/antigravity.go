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
	"unicode/utf8"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
)

// settingsDir is the name the runtime keeps this adapter's settings under.
const settingsDir = "duq"

// agentName is the name of the agent file that replaces the runtime's own agent.
const agentName = "duq"

// settings make the runtime ask permission for every tool that remains.
const settings = `{"toolPermission":"strict"}`

// agentFile is the format of the agent file, of its name, whether tools are offered and the system text: no built-in
// tools and no MCP server of its own; with tools, the agent inherits the MCP server the session request names.
const agentFile = `---
name: %q
description: "Duq"
mainAgent: true
subagent: false
inheritMcp: %t
tools: []
mcpServers: []
---
# Instructions
%s`

// sessionNotFound is the JSON-RPC error code of the runtime for a session it does not have.
const sessionNotFound = -32002

// authenticationRequired is the JSON-RPC error code of the runtime for a session request while it is signed out.
const authenticationRequired = -32000

// requestLimit is the most bytes of text of one request the runtime passes to the model with nothing cut: it gives
// the model 192,000 bytes of a request it wraps, its own trailer after the text included, and drops the rest without
// an error. Measured on the Antigravity CLI 1.5.32 (the change context-fits-runtime).
const requestLimit = 191589

// goesOn ends every request of a prompt but the last.
const goesOn = "\n\n[This message is one part of a longer one and stops where the next part goes on. Do not act on it and call no tool. Reply with the single word OK.]"

// Adapter returns the adapter of the Antigravity CLI. The vendor's installer puts the executable at ~/.local/bin/agy.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New:                New,
		RuntimeSignIn:      RuntimeSignIn,
		RuntimeSignInSteps: runtimeSignInSteps(),
		Login:              Login,
		SignedIn:           SignedIn,
		Runtime:            true,
		Setup: adapter.Setup{
			Description: "Google Antigravity CLI, your Google account",
			Install:     "curl -fsSL https://antigravity.google/cli/install.sh | bash",
			Executable:  ".local/bin/agy",
		},
	}
}

// Engine runs calls on the Antigravity CLI.
type Engine struct {
	*process.Kept[*runtime]
}

// New returns the engine. The runtime starts with the first call.
func New(cfg adapter.Config) engine.Engine {
	return newEngine(cfg, mcpbridge.Loopback(cfg.Listen))
}

// newEngine returns the engine of the configuration whose bridge listen serves.
func newEngine(cfg adapter.Config, listen mcpbridge.Listen) *Engine {
	return &Engine{Kept: process.NewKept[*runtime](cfg, listen)}
}

// SignedIn runs "<runtime> login --status" with the environment and directory the engine runs it with: the exit
// status 0 means signed in, 1 signed out, and any other is an error. The CLI verifies its saved credentials with its
// provider, and ends with 1 as well when it could not reach it.
func SignedIn(ctx context.Context, cfg adapter.Config) (bool, error) {
	err := command(ctx, cfg, "login", "--status").Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// command returns the runtime's command with args, in the engine's directory, with the engine's environment and
// none of this process's.
func command(ctx context.Context, cfg adapter.Config, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, cfg.Place.Command, args...) //nolint:gosec // G204: the runtime's command is the adapter's configuration.
	cmd.Dir = cfg.Place.Dir
	cmd.Env = []string{
		"HOME=" + cfg.Place.Dir,
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1",
		"AGY_CLI_AUTO_COMPACT_OVERRIDE=100%",
	}
	return cmd
}

// Step gives the context to the runtime in the session of the request, or in a session built from the context, with
// the tools of the offer, giving written what the model writes. A prompt the runtime would cut is given as several
// requests in order; the answer of the last is the step's, and the failure of any fails it.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return e.Run(ctx, req, func(ctx context.Context, offer mcpbridge.Offer, written *step.Written) (process.Answer, error) {
		rt, err := e.running(ctx, req.System, offer)
		if err != nil {
			return process.Answer{}, err
		}
		session, fresh, err := rt.open(ctx, req.Session)
		if hasCode(err, authenticationRequired) {
			return process.Answer{}, engine.ErrSignedOut
		}
		if err != nil {
			return process.Answer{}, rt.cause(err)
		}
		var answer process.Answer
		reqs := requests(transcript.Prompt(req, fresh))
		for i, blocks := range reqs {
			c := &call{session: acp.SessionId(session), written: written, carries: i < len(reqs)-1}
			resp, err := rt.prompt(ctx, c, blocks)
			if err != nil {
				return process.Answer{}, rt.cause(err)
			}
			if answer, err = c.answer(resp); err != nil {
				return process.Answer{}, err
			}
		}
		answer.Session = session
		return answer, nil
	})
}

// running returns the running runtime process, starting one when there is none, the last one has exited, or it was
// started with another system text, MCP bridge address or offered tools.
func (e *Engine) running(ctx context.Context, system string, offer mcpbridge.Offer) (*runtime, error) {
	return e.Running(func(rt *runtime) bool { return rt.serves(system, offer) }, func() (*runtime, error) {
		if err := writeFiles(e.Config.Place.Dir, system, offer.URL != ""); err != nil {
			return nil, err
		}
		return e.start(ctx, system, offer)
	})
}

// writeFiles replaces the settings file and the agent file the runtime reads.
func writeFiles(dir, system string, tools bool) error {
	settingsPath := filepath.Join(dir, ".gemini", "antigravity-cli", settingsDir, "settings.json")
	agentPath := filepath.Join(dir, ".gemini", "config", "agents", agentName+".md")
	agent := fmt.Sprintf(agentFile, agentName, tools, system)
	for path, data := range map[string]string{settingsPath: settings, agentPath: agent} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := atomicfile.Write(path, []byte(data), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// requests returns the requests a prompt is given to the runtime as, each its text blocks. A prompt within requestLimit
// is one request of a block per text. A larger one is its texts joined, as the runtime joins them, in pieces of one
// block each: every piece but the last is the longest that ends at a character's boundary and is within requestLimit
// with goesOn after it.
func requests(prompt []string) [][]acp.ContentBlock {
	rest := strings.Join(prompt, "")
	if len(rest) <= requestLimit {
		return [][]acp.ContentBlock{blocks(prompt)}
	}
	var out [][]acp.ContentBlock
	for len(rest) > requestLimit {
		cut := requestLimit - len(goesOn)
		for !utf8.RuneStart(rest[cut]) {
			cut--
		}
		out = append(out, []acp.ContentBlock{acp.TextBlock(rest[:cut] + goesOn)})
		rest = rest[cut:]
	}
	return append(out, []acp.ContentBlock{acp.TextBlock(rest)})
}

// blocks returns the texts as text blocks.
func blocks(prompt []string) []acp.ContentBlock {
	out := make([]acp.ContentBlock, 0, len(prompt))
	for _, text := range prompt {
		out = append(out, acp.TextBlock(text))
	}
	return out
}
