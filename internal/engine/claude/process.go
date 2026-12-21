package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
)

// errNoResult is the outcome of a call whose CLI exited without a result.
var errNoResult = errors.New("the Claude CLI exited without a result.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.

// run is what a process of the CLI runs with: the system text, the session, and whether Duq's tools are offered.
type run struct {
	system, session string
	tools           bool
}

// cli is one process of the CLI.
type cli struct {
	run
	proc *process.Process
	out  *bufio.Reader
}

// Process returns the process of the CLI.
func (p *cli) Process() *process.Process { return p.proc }

// start starts the process with the token for r: in the session of r when it names one, else in a new session, with
// the MCP configuration of the offer when r offers tools.
func start(cfg adapter.Config, token string, r run, offer mcpbridge.Offer) (*cli, error) {
	fresh := r.session == ""
	if fresh {
		r.session = uuid.NewV4().String()
	}
	// The process outlives the call that starts it: it stops with the engine's Stop or Close.
	cmd, err := command(context.Background(), cfg, token, arguments(cfg, r, fresh)...)
	if err == nil && r.tools {
		err = writeMCPConfig(cfg, offer.URL, offer.Authorization)
	}
	if err != nil {
		return nil, err
	}
	proc, err := process.Start(cmd, cfg.Log)
	if err != nil {
		return nil, err
	}
	return &cli{run: r, proc: proc, out: bufio.NewReader(proc.Stdout)}, nil
}

// arguments returns the arguments of the CLI for the model of cfg and r: a new session when fresh, else the one to
// resume. The CLI writes the events of the call as they happen, with the words of the model's thinking, which the CLI
// leaves out unless asked (--thinking-display is how the Agent SDK asks for it). With tools, Duq's loopback MCP server
// of the MCP configuration is the sole allowed tool source.
func arguments(cfg adapter.Config, r run, fresh bool) []string {
	sessionFlag := "--resume"
	if fresh {
		sessionFlag = "--session-id"
	}
	args := []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--thinking-display", "summarized",
		"--model", cfg.Model, "--system-prompt", r.system,
		"--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands",
		sessionFlag, r.session,
	}
	if r.tools {
		args = append(args, "--mcp-config", mcpConfigPath(cfg), "--allowedTools", mcpbridge.ToolPrefix+"*")
	}
	return args
}

// mcpConfigPath returns the path of the CLI's MCP configuration file.
func mcpConfigPath(cfg adapter.Config) string { return filepath.Join(cliDir(cfg), "mcp.json") }

// writeMCPConfig writes the CLI's MCP configuration file pointing to Duq's loopback bridge, which the CLI presents
// authorization to, into the CLI's directory, which the CLI's command has created.
func writeMCPConfig(cfg adapter.Config, url, authorization string) error {
	type server struct {
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	data, err := json.Marshal(map[string]map[string]server{"mcpServers": {
		mcpbridge.ServerName: {Type: "http", URL: url, Headers: map[string]string{"Authorization": authorization}},
	}})
	if err != nil {
		return err
	}
	return atomicfile.Write(mcpConfigPath(cfg), data, 0o600)
}

// textBlock is a text block of a user message.
type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// userLine is a line of the input: one user message.
type userLine struct {
	Type    string `json:"type"`
	Message struct {
		Role    string      `json:"role"`
		Content []textBlock `json:"content"`
	} `json:"message"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
}

// send writes the texts to the input as one user message.
func (p *cli) send(texts []string) error {
	line := userLine{Type: "user"}
	line.Message.Role = "user"
	for _, text := range texts {
		line.Message.Content = append(line.Message.Content, textBlock{Type: "text", Text: text})
	}
	data, err := json.Marshal(line)
	if err != nil {
		return err
	}
	_, err = p.proc.Stdin.Write(append(data, '\n'))
	return err
}

// outputLine is what the adapter reads of a line of the output.
type outputLine struct {
	Type string `json:"type"`
	// Subtype is the kind of a system line.
	Subtype string `json:"subtype"`
	// Event is the model's event of a stream_event line.
	Event struct {
		Type         string `json:"type"`
		ContentBlock struct {
			Type string `json:"type"`
		} `json:"content_block"`
		Delta struct {
			Type     string `json:"type"`
			Thinking string `json:"thinking"`
			Text     string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	// Error is the error of an assistant line.
	Error   string `json:"error"`
	Message struct {
		Content []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"content"`
	} `json:"message"`
	IsError              bool     `json:"is_error"`
	Result               string   `json:"result"`
	Errors               []string `json:"errors"`
	StopReason           string   `json:"stop_reason"`
	SessionID            string   `json:"session_id"`
	StartupFailureReason string   `json:"startup_failure_reason"`
	// Usage is nil when the line reports no usage.
	Usage *struct {
		InputTokens              int64 `json:"input_tokens"`
		CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
		OutputTokens             int64 `json:"output_tokens"`
	} `json:"usage"`
}

// next reads the next line of the output; the end of the output is errNoResult.
func (p *cli) next() (outputLine, error) {
	var line outputLine
	data, err := p.out.ReadBytes('\n')
	switch {
	case errors.Is(err, io.EOF):
		return line, errNoResult
	case err != nil:
		return line, err
	}
	if err := json.Unmarshal(data, &line); err != nil {
		return line, fmt.Errorf("the Claude CLI wrote %q: %w", data, err)
	}
	return line, nil
}

// progress is what the model of a call has written so far, reported to watch, which may be nil.
type progress struct {
	watch func(dialog.Message)
	// thought is set once the model has started to think.
	thought   bool
	reasoning strings.Builder
	// text is the text block being written: the result of the call holds the last one.
	text strings.Builder
}

// read takes the model's progress from a line, with or without a watch, and reports the message as it stands: on the
// start of a thinking block, on every piece of thinking or text, and on the CLI's sign that the model is still
// thinking.
func (p *progress) read(line outputLine) {
	if p.take(line) && p.watch != nil {
		p.watch(p.message())
	}
}

// take takes the model's progress from a line and reports whether the line is one to report the message on.
func (p *progress) take(line outputLine) bool {
	if line.Type == "system" {
		return line.Subtype == "thinking_tokens"
	}
	if line.Type != "stream_event" {
		return false
	}
	e := line.Event
	switch {
	case e.Type == "content_block_start" && e.ContentBlock.Type == "thinking":
		p.thought = true
		p.text.Reset()
		return true
	case e.Type == "content_block_start" && e.ContentBlock.Type == "text":
		p.text.Reset()
	case e.Delta.Type == "thinking_delta":
		p.thought = true
		p.reasoning.WriteString(e.Delta.Thinking)
		return true
	case e.Delta.Type == "text_delta":
		p.text.WriteString(e.Delta.Text)
		return true
	}
	return false
}

// message returns the model's message as it stands: a reasoning part once it has started to think, then a text part
// when the text block being written has any.
func (p *progress) message() dialog.Message {
	return engine.Message(p.thought, p.reasoning.String(), p.text.String())
}

// outcome returns the answer of a result line with the reasoning streamed before it, or the error it names.
func (l outputLine) outcome(reasoning string) (process.Answer, error) {
	switch {
	case l.StopReason == "max_tokens":
		return process.Answer{}, engine.ErrCutOff
	case l.StopReason == "refusal":
		return process.Answer{}, engine.ErrRefused
	case l.IsError:
		return process.Answer{}, fmt.Errorf("the Claude CLI failed: %s", l.failure())
	case l.Result == "":
		return process.Answer{}, engine.ErrNoText
	case l.Usage == nil:
		return process.Answer{}, engine.ErrNoUsage
	}
	u := l.Usage
	return process.Answer{
		Reasoning: reasoning,
		Text:      l.Result,
		Usage: dialog.Usage{
			InputTokens:          u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens,
			OutputTokens:         u.OutputTokens,
			CacheReadInputTokens: u.CacheReadInputTokens,
		},
		Session: l.SessionID,
	}, nil
}

// failure returns the text of a failed result: the result, or the first of its errors.
func (l outputLine) failure() string {
	if l.Result == "" && len(l.Errors) > 0 {
		return l.Errors[0]
	}
	return l.Result
}
