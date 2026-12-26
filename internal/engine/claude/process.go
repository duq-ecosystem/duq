package claude

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/step"
)

// errNoResult is the outcome of a call whose CLI exited without a result.
var errNoResult = errors.New("the Claude CLI exited without a result.")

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
func (e *Engine) start(token string, r run, offer mcpbridge.Offer) (*cli, error) {
	cfg := e.Config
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
	proc, err := e.Start(cmd, cfg.Log)
	if err != nil {
		return nil, err
	}
	return &cli{run: r, proc: proc, out: bufio.NewReader(proc.Stdout)}, nil
}

// toolPrefix is the prefix the Claude CLI gives the name of each tool of Duq's server: mcp__<server>__<tool>.
const toolPrefix = "mcp__" + mcpbridge.ServerName + "__"

// arguments returns the arguments of the CLI for the model of cfg and r: a new session when fresh, else the one to
// resume. The CLI writes the events of the call as they happen, with the words of the model's thinking, which the CLI
// leaves out unless asked (--thinking-display is how the Agent SDK asks for it), and writes back each message of the
// user when it takes it. With tools, Duq's loopback MCP server
// of the MCP configuration is the sole allowed tool source.
func arguments(cfg adapter.Config, r run, fresh bool) []string {
	sessionFlag := "--resume"
	if fresh {
		sessionFlag = "--session-id"
	}
	args := []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--thinking-display", "summarized", "--replay-user-messages",
		"--model", cfg.Model, "--system-prompt", r.system,
		"--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands",
		sessionFlag, r.session,
	}
	if r.tools {
		args = append(args, "--mcp-config", mcpConfigPath(cfg), "--allowedTools", toolPrefix+"*")
	}
	return args
}

// mcpConfigPath returns the path of the CLI's MCP configuration file.
func mcpConfigPath(cfg adapter.Config) string {
	name := "mcp.json"
	if cfg.Slot != "" {
		name = "mcp-" + cfg.Slot + ".json"
	}
	return filepath.Join(cliDir(cfg), name)
}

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

// contentBlock is one block of a user message in the Claude CLI stream-json protocol.
type contentBlock struct {
	Type   string       `json:"type"`
	Text   string       `json:"text,omitempty"`
	Source *blockSource `json:"source,omitempty"`
}

// blockSource carries base64-encoded binary data for image or document content blocks.
type blockSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// userLine is a line of the input: one user message.
type userLine struct {
	Type    string `json:"type"`
	Message struct {
		Role    string         `json:"role"`
		Content []contentBlock `json:"content"`
	} `json:"message"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
}

// userBlocks builds the stream-json content blocks for prompt text and native binary blobs.
func userBlocks(text string, blobs []dialog.Part) []contentBlock {
	blocks := make([]contentBlock, 0, len(blobs)+1)
	if text != "" || len(blobs) == 0 {
		blocks = append(blocks, contentBlock{Type: "text", Text: text})
	}
	for _, b := range blobs {
		switch {
		case b.IsImage():
			blocks = append(blocks, contentBlock{
				Type: "image",
				Source: &blockSource{
					Type:      "base64",
					MediaType: b.MimeType,
					Data:      base64.StdEncoding.EncodeToString(b.Data),
				},
			})
		case b.IsPDF():
			blocks = append(blocks, contentBlock{
				Type: "document",
				Source: &blockSource{
					Type:      "base64",
					MediaType: "application/pdf",
					Data:      base64.StdEncoding.EncodeToString(b.Data),
				},
			})
		}
	}
	return blocks
}

// messageBlocks builds the stream-json content blocks for one joining dialog.Message.
func messageBlocks(m dialog.Message) []contentBlock {
	var texts []string
	if t := m.Text(); t != "" {
		texts = append(texts, t)
	}
	var blobs []dialog.Part
	for _, p := range m.Parts {
		if p.Type != dialog.Blob {
			continue
		}
		if p.IsImage() || p.IsPDF() {
			blobs = append(blobs, p)
		} else {
			texts = append(texts, p.InlineText())
		}
	}
	return userBlocks(strings.Join(texts, "\n\n"), blobs)
}

// sendBlocks writes blocks to the input as one user message.
func (p *cli) sendBlocks(blocks []contentBlock) error {
	line := userLine{Type: "user"}
	line.Message.Role = "user"
	line.Message.Content = blocks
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
	// Event is the model's event of a stream_event line. A message_start event holds the input counts of its model
	// call, a message_delta event its output count.
	Event struct {
		Type    string `json:"type"`
		Message struct {
			Usage *usage `json:"usage"`
		} `json:"message"`
		Usage *struct {
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
		ContentBlock struct {
			Type string `json:"type"`
		} `json:"content_block"`
		Delta struct {
			Type     string `json:"type"`
			Thinking string `json:"thinking"`
			Text     string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	// IsReplay is set on a user line that writes back what the CLI took of its input: Message holds a block for each
	// line of the input it took at once.
	IsReplay bool `json:"isReplay"`
	Message  struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	// Error is the error of an assistant line.
	Error                string   `json:"error"`
	IsError              bool     `json:"is_error"`
	Result               string   `json:"result"`
	Errors               []string `json:"errors"`
	StopReason           string   `json:"stop_reason"`
	SessionID            string   `json:"session_id"`
	StartupFailureReason string   `json:"startup_failure_reason"`
}

// usage is the token counts of a model call.
type usage struct {
	InputTokens              int64 `json:"input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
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

// write gives written what the model wrote in the line: the start of a thinking block and the CLI's sign that the
// model is still thinking show that it thinks, the start of a tool use drops the text of its model call, and the
// pieces of thinking and of text are added.
func (l outputLine) write(written *step.Written) {
	e := l.Event
	switch {
	case l.Type == "system" && l.Subtype == "thinking_tokens":
		written.Reasoning("")
	case l.Type != "stream_event":
	case e.Type == "content_block_start" && e.ContentBlock.Type == "thinking":
		written.Reasoning("")
	case e.Type == "content_block_start" && e.ContentBlock.Type == "tool_use":
		written.ToolCalled()
	case e.Delta.Type == "thinking_delta":
		written.Reasoning(e.Delta.Thinking)
	case e.Delta.Type == "text_delta":
		written.Text(e.Delta.Text)
	}
}

// count returns the usage of the last model call after the line, given last, the one before it, nil when none was
// read: the counts of a message_start event, with the output count of a later message_delta event.
func (l outputLine) count(last *usage) *usage {
	switch {
	case l.Type != "stream_event":
	case l.Event.Message.Usage != nil:
		return l.Event.Message.Usage
	case l.Event.Usage != nil && last != nil:
		counted := *last
		counted.OutputTokens = l.Event.Usage.OutputTokens
		return &counted
	}
	return last
}

// taken returns how many messages of its input the CLI writes back in the line: the blocks of the line, as the CLI
// joins the messages that came while the model wrote into one.
func (l outputLine) taken() (int, error) {
	if !l.IsReplay {
		return 0, nil
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(l.Message.Content, &blocks); err != nil {
		return 0, fmt.Errorf("the Claude CLI wrote back the message %s: %w", l.Message.Content, err)
	}
	return len(blocks), nil
}

// failure returns the text of a failed result: the result, or the first of its errors.
func (l outputLine) failure() string {
	if l.Result == "" && len(l.Errors) > 0 {
		return l.Errors[0]
	}
	return l.Result
}
