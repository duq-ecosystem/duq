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

	engagy "github.com/duq-ecosystem/engine/antigravity"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
)

// settingsDir is the name the runtime keeps this adapter's settings under.
const settingsDir = "duq"

// agentName returns the name of the agent file that replaces the runtime's own agent for slot.
func agentName(slot string) string {
	if slot == "" {
		return "duq"
	}
	return "duq-" + slot
}

// settings make the runtime ask permission for every tool that remains.
const settings = `{"toolPermission":"strict"}`

// agentFile is the format of the agent file, of its name, whether tools are offered and the system text: none of
// the runtime's own instructions, no built-in tools and no MCP server of its own; with tools, the agent inherits the
// MCP server the session request names.
const agentFile = `---
name: %q
description: "Duq"
mainAgent: true
subagent: false
excludeDefaultComponents: true
inheritMcp: %t
tools: []
mcpServers: []
---
# Instructions
%s`

// sessionNotFound is the JSON-RPC error code of the runtime for a session it does not have.
const sessionNotFound = engagy.SessionNotFoundCode

// authenticationRequired is the JSON-RPC error code of the runtime for a session request while it is signed out.
const authenticationRequired = engagy.AuthRequiredCode

// maxPromptBytes is the most bytes of text of one ACP prompt RPC the runtime gives the model whole: it cuts a longer
// single RPC without an error. Measured on the Antigravity CLI 1.5.32: 191,589 bytes passed whole and 191,590 did not;
// the bound is per Prompt RPC, not per session, so cold fresh sessions larger than maxPromptBytes stream history in
// bounded chunks before sending the active turn prompt.
const maxPromptBytes = 191_589

// resultBytes is the most bytes of a tool's result the runtime gives the model whole: of a longer one the model sees the
// ends and the name of a file, which it has no tool to open. Measured on the Antigravity CLI 1.5.32: 10,240 bytes passed
// whole and 10,241 did not; the bound is of all blocks of a result together, and no setting moves it.
const resultBytes = 10_240

// text returns the bytes of the text the runtime gives the model for the context of the request: the system text and
// the prompt that builds a new session.
func text(req engine.Request) int {
	return len(req.System) + len(transcript.Prompt(req, true))
}

// Adapter returns the adapter of the Antigravity CLI. The vendor's installer puts the executable at ~/.local/bin/agy.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New:                New,
		Text:               text,
		RequestBytes:       adapter.Window.RequestBytes,
		RuntimeSignIn:      RuntimeSignIn,
		RuntimeSignInSteps: runtimeSignInSteps(),
		Login:              Login,
		SignedIn:           SignedIn,
		Quota:              Quota,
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
	return &Engine{Kept: process.NewKept[*runtime](cfg, listen, resultBytes)}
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
// the tools of the offer and the messages that join the step, giving written what the model writes.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	steerer := &imageSteerer{}
	if req.Tools != nil {
		req.Tools = mcpbridge.WithImageSteerer(req.Tools, steerer.steer)
	}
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
		fullPrompt := transcript.Prompt(req, fresh)
		seedUsage := dialog.Usage{UsageState: dialog.UsageUnavailable}
		if fresh && len(fullPrompt) > maxPromptBytes {
			var prefix []string
			prefix, fullPrompt = splitPromptChunks(fullPrompt, maxPromptBytes)
			seedUsage, err = rt.seedHistoryChunks(ctx, session, prefix)
			if err != nil {
				return process.Answer{Usage: seedUsage}, err
			}
		}
		c := newCall(session, written)
		steerer.bind(rt, c)
		answer, err := rt.prompt(ctx, c, promptBlocks(fullPrompt, mediaBlobs(req)), req.Joining)
		answer.Usage = seedUsage.Add(answer.Usage)
		answer.Session = session
		return answer, err
	})
}

func splitPromptChunks(fullText string, limit int) ([]string, string) {
	const historyEnd = "</conversation_history>\n\n"
	if idx := strings.Index(fullText, historyEnd); idx >= 0 {
		cut := idx + len(historyEnd)
		tail := fullText[cut:]
		if len(tail) > 0 && len(tail) <= limit {
			return chunkUTF8(fullText[:cut], limit), tail
		}
	}
	chunks := chunkUTF8(fullText, limit)
	return chunks[:len(chunks)-1], chunks[len(chunks)-1]
}

func chunkUTF8(s string, limit int) []string {
	var out []string
	for len(s) > limit {
		end := limit
		for end > 0 && !utf8.RuneStart(s[end]) {
			end--
		}
		if nl := strings.LastIndexByte(s[:end], '\n'); nl >= max(1, end-4096) {
			end = nl + 1
		}
		out = append(out, s[:end])
		s = s[end:]
	}
	if len(s) > 0 {
		out = append(out, s)
	}
	return out
}

// running returns the running runtime process, starting one when there is none, the last one has exited, or it was
// started with another system text, MCP bridge address or offered tools.
func (e *Engine) running(ctx context.Context, system string, offer mcpbridge.Offer) (*runtime, error) {
	return e.Running(func(rt *runtime) bool { return rt.serves(system, offer) }, func() (*runtime, error) {
		if err := writeFiles(e.Config.Place.Dir, e.Config.Slot, system, offer.URL != ""); err != nil {
			return nil, err
		}
		return e.start(ctx, system, offer)
	})
}

// writeFiles replaces the settings file and the agent file the runtime reads.
func writeFiles(dir, slot, system string, tools bool) error {
	settingsPath := filepath.Join(dir, ".gemini", "antigravity-cli", settingsDir, "settings.json")
	name := agentName(slot)
	agentPath := filepath.Join(dir, ".gemini", "config", "agents", name+".md")
	agent := fmt.Sprintf(agentFile, name, tools, system)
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
