package claude

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
)

const (
	mcpToolPrefix  = "mcp__" + mcpbridge.ServerName + "__"
	mcpAllowedRule = mcpToolPrefix + "*"
)

// errSessionLost is the outcome of a call in a session the CLI does not have.
var errSessionLost = errors.New("the Claude CLI has no such session")

// process is one process of the CLI.
type process struct {
	cfg engine.Config
	// system is the system text, session the session, and mcpConfig the MCP config path the process runs with.
	system    string
	session   string
	mcpConfig string
	run       started
	stdout    io.ReadCloser
	out       *bufio.Reader
	// ended is set once the adapter has asked the process to end: an exit after it is not reported.
	ended atomic.Bool
	// exited is closed once the process has exited.
	exited chan struct{}
}

// start starts the process with the token, in the session: a new one when fresh, else the one to resume.
func start(cfg engine.Config, token, system, session string, fresh bool, mcpConfig string) (*process, error) {
	// The process outlives the call that starts it: it stops with stop or close.
	cmd, err := command(context.Background(), cfg, token, arguments(cfg.Model, system, session, fresh, mcpConfig)...)
	if err != nil {
		return nil, err
	}
	p, err := launch(cfg, func() (started, error) { return startCommand(cmd) })
	if err != nil {
		return nil, err
	}
	p.system, p.session, p.mcpConfig = system, session, mcpConfig
	return p, nil
}

// started is a started process: its standard streams, how it is killed, and its wait, which returns once it has
// exited and its outputs are closed.
type started struct {
	stdin          io.WriteCloser
	stdout, stderr io.ReadCloser
	kill           func() error
	wait           func() error
}

// startCommand starts cmd with pipes as its standard streams.
func startCommand(cmd *exec.Cmd) (started, error) {
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return started{}, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return started{}, errors.Join(err, stdoutR.Close(), stdoutW.Close())
	}
	cmd.Stdout, cmd.Stderr = stdoutW, stderrW
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	// The child holds its own copies of the write ends; the reads end when it exits.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return started{}, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	kill := func() error {
		if err := cmd.Process.Kill(); !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		return nil
	}
	return started{stdin: stdin, stdout: stdoutR, stderr: stderrR, kill: kill, wait: cmd.Wait}, nil
}

// arguments returns the arguments of the CLI for the model and the system text in the session: a new one when fresh,
// else the one to resume. The CLI writes the events of the call as they happen, with the words of the model's thinking,
// which the CLI leaves out unless asked (--thinking-display is how the Agent SDK asks for it). When mcpConfig is set,
// Duq's loopback MCP server is the sole allowed tool source.
func arguments(model, system, session string, fresh bool, mcpConfig string) []string {
	sessionFlag := "--resume"
	if fresh {
		sessionFlag = "--session-id"
	}
	args := []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--thinking-display", "summarized",
		"--model", model, "--system-prompt", system,
		"--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands",
		sessionFlag, session,
	}
	if mcpConfig != "" {
		args = append(args, "--mcp-config", mcpConfig, "--allowedTools", mcpAllowedRule)
	}
	return args
}

// writeMCPConfig writes the CLI's MCP configuration file pointing to Duq's loopback bridge.
func writeMCPConfig(dir, url, token string) (string, error) {
	type server struct {
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	cfg := struct {
		MCPServers map[string]server `json:"mcpServers"`
	}{
		MCPServers: map[string]server{
			mcpbridge.ServerName: {
				Type:    "http",
				URL:     url,
				Headers: map[string]string{"Authorization": "Bearer " + token},
			},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "claude", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// launch starts a process of the CLI with run.
func launch(cfg engine.Config, run func() (started, error)) (*process, error) {
	r, err := run()
	if err != nil {
		return nil, err
	}
	p := &process{cfg: cfg, run: r, stdout: r.stdout, out: bufio.NewReader(r.stdout), exited: make(chan struct{})}
	go p.logStderr(r.stderr)
	go func() {
		status := r.wait()
		if !p.ended.Load() {
			p.cfg.Log.Info("engine exited", "status", status)
		}
		close(p.exited)
	}()
	return p, nil
}

// newSession returns a new session identifier, a random UUID of version 4.
func newSession() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// logStderr writes every line the process writes to its standard error to the log.
func (p *process) logStderr(stderr io.ReadCloser) {
	lines := bufio.NewScanner(stderr)
	for lines.Scan() {
		p.cfg.Log.Info("engine stderr", "line", lines.Text())
	}
	if err := errors.Join(lines.Err(), stderr.Close()); err != nil {
		p.cfg.Log.Error("engine stderr", "error", err)
	}
}

// running reports whether the process has not exited.
func (p *process) running() bool {
	select {
	case <-p.exited:
		return false
	default:
		return true
	}
}

// serves reports whether the process runs with the system text, MCP config path, and named session.
func (p *process) serves(system, session, mcpConfig string) bool {
	return p.running() && p.system == system && session != "" && p.session == session && p.mcpConfig == mcpConfig
}

// kill kills the process, unless it has exited.
func (p *process) kill() {
	p.ended.Store(true)
	if err := p.run.kill(); err != nil {
		p.cfg.Log.Error("engine kill", "error", err)
	}
}

// stop kills the process and waits until it has exited.
func (p *process) stop() error {
	p.kill()
	<-p.exited
	return p.stdout.Close()
}

// close closes the input of the process and waits until it has exited.
func (p *process) close() error {
	p.ended.Store(true)
	err := p.run.stdin.Close()
	<-p.exited
	return errors.Join(err, p.stdout.Close())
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
func (p *process) send(texts []string) error {
	line := userLine{Type: "user"}
	line.Message.Role = "user"
	for _, text := range texts {
		line.Message.Content = append(line.Message.Content, textBlock{Type: "text", Text: text})
	}
	data, err := json.Marshal(line)
	if err != nil {
		return err
	}
	_, err = p.run.stdin.Write(append(data, '\n'))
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
			Type     string `json:"type"`
			Name     string `json:"name"`
			Thinking string `json:"thinking"`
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
func (p *process) next() (outputLine, error) {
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

// read takes the model's progress from a line and reports the message as it stands: on the start of a thinking block,
// on every piece of thinking or text, and on the CLI's sign that the model is still thinking.
func (p *progress) read(line outputLine) {
	if p.watch != nil && p.take(line) {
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
	message := dialog.Message{Role: dialog.Assistant}
	if p.thought {
		message.Parts = append(message.Parts, dialog.Part{Type: dialog.Reasoning, Content: p.reasoning.String()})
	}
	if p.text.Len() > 0 {
		message.Parts = append(message.Parts, dialog.Part{Type: dialog.Text, Content: p.text.String()})
	}
	return message
}

// outcome returns the answer of a result line, or the error it names.
func (l outputLine) outcome(reasoning string, toolParts []dialog.Part) (engine.Reply, error) {
	switch {
	case l.StopReason == "max_tokens":
		return engine.Reply{}, engine.ErrCutOff
	case l.StopReason == "refusal":
		return engine.Reply{}, engine.ErrRefused
	case l.IsError:
		return engine.Reply{}, fmt.Errorf("the Claude CLI failed: %s", l.failure())
	case l.Result == "":
		return engine.Reply{}, engine.ErrNoText
	case l.Usage == nil:
		return engine.Reply{}, engine.ErrNoUsage
	}
	message := dialog.Message{Role: dialog.Assistant}
	if reasoning != "" {
		message.Parts = append(message.Parts, dialog.Part{Type: dialog.Reasoning, Content: reasoning})
	}
	message.Parts = append(message.Parts, toolParts...)
	message.Parts = append(message.Parts, dialog.Part{Type: dialog.Text, Content: l.Result})
	u := l.Usage
	return engine.Reply{
		Message: message,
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
