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
	"sync/atomic"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// errSessionLost is the outcome of a call in a session the CLI does not have.
var errSessionLost = errors.New("the Claude CLI has no such session")

// process is one process of the CLI.
type process struct {
	cfg engine.Config
	// system is the system text and session the session the process runs with.
	system  string
	session string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *os.File
	out     *bufio.Reader
	// ended is set once the adapter has asked the process to end: an exit after it is not reported.
	ended atomic.Bool
	// exited is closed once the process has exited.
	exited chan struct{}
}

// start starts the process with the token, in the session: a new one when fresh, else the one to resume.
func start(cfg engine.Config, token, system, session string, fresh bool) (*process, error) {
	args := []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--model", cfg.Model, "--system-prompt", system,
		"--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands",
		"--resume", session,
	}
	if fresh {
		args[len(args)-2] = "--session-id"
	}
	// The process outlives the call that starts it: it stops with stop or close.
	cmd, err := command(context.Background(), cfg, token, args...)
	if err != nil {
		return nil, err
	}
	p, err := launch(cfg, cmd)
	if err != nil {
		return nil, err
	}
	p.system, p.session = system, session
	return p, nil
}

// launch starts cmd as a process of the CLI.
func launch(cfg engine.Config, cmd *exec.Cmd) (*process, error) {
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stdoutW.Close())
	}
	cmd.Stdout, cmd.Stderr = stdoutW, stderrW
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	// The child holds its own copies of the write ends; the reads end when it exits.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	p := &process{
		cfg: cfg, cmd: cmd, stdin: stdin,
		stdout: stdoutR, out: bufio.NewReader(stdoutR), exited: make(chan struct{}),
	}
	go p.logStderr(stderrR)
	go func() {
		status := cmd.Wait()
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
func (p *process) logStderr(stderr *os.File) {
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

// serves reports whether the process runs with the system text in the named session.
func (p *process) serves(system, session string) bool {
	return p.running() && p.system == system && session != "" && p.session == session
}

// kill kills the process, unless it has exited.
func (p *process) kill() {
	p.ended.Store(true)
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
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
	err := p.stdin.Close()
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
	_, err = p.stdin.Write(append(data, '\n'))
	return err
}

// outputLine is what the adapter reads of a line of the output.
type outputLine struct {
	Type string `json:"type"`
	// Error is the error of an assistant line.
	Error   string `json:"error"`
	Message struct {
		Content []struct {
			Type     string `json:"type"`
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

// outcome returns the answer of a result line, or the error it names.
func (l outputLine) outcome(reasoning string) (engine.Reply, error) {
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
	message.Parts = append(message.Parts, dialog.Part{Type: dialog.Text, Content: l.Result})
	u := l.Usage
	return engine.Reply{
		Message: message,
		Usage:   dialog.Usage{InputTokens: u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens, OutputTokens: u.OutputTokens},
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
