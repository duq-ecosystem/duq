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
	// Event is the model's event of a stream_event line. A message_start event holds the message ID and input counts of
	// its model call, a message_delta event its updated output and thinking counts.
	Event struct {
		Type    string `json:"type"`
		Message struct {
			ID    string `json:"id"`
			Usage *usage `json:"usage"`
		} `json:"message"`
		Usage        *usage `json:"usage"`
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
	// Usage is the cumulative usage reported by a result line for the sub-turn it closes.
	Usage *usage `json:"usage"`
}

// usage is the token counts of a model call or result line.
type usage struct {
	InputTokens              int64 `json:"input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	OutputTokensDetails      *struct {
		ThinkingTokens int64 `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
	ThinkingTokens int64 `json:"thinking_tokens"`
}

// dialog converts Anthropic/Claude usage counts into dialog.Usage while keeping InputTokens as the full input total
// (uncached + cache_creation + cache_read) and ReasoningOutputTokens as a subset of OutputTokens.
func (u usage) dialog() dialog.Usage {
	thinking := u.ThinkingTokens
	if u.OutputTokensDetails != nil {
		thinking = u.OutputTokensDetails.ThinkingTokens
	}
	return dialog.Usage{
		InputTokens:              u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens,
		OutputTokens:             u.OutputTokens,
		CacheReadInputTokens:     u.CacheReadInputTokens,
		CacheCreationInputTokens: u.CacheCreationInputTokens,
		ReasoningOutputTokens:    thinking,
	}
}

// usageTracker accumulates token usage across every model call in one step without double-counting repeated
// snapshots for the same message.id or duplicating result.usage when stream_event usage was already recorded.
type usageTracker struct {
	order            []string
	byID             map[string]usage
	activeID         string
	anonSeq          int
	turnStreamEvents bool
	resultFallback   dialog.Usage
	hasResult        bool
}

func (t *usageTracker) record(l outputLine) {
	switch {
	case l.Type == "stream_event" && l.Event.Message.Usage != nil:
		t.recordStart(l.Event.Message.ID, *l.Event.Message.Usage)
	case l.Type == "stream_event" && l.Event.Usage != nil:
		t.recordDelta(*l.Event.Usage)
	case l.Type == "result":
		t.recordResult(l)
	}
}

func (t *usageTracker) ensureEntry(id string) string {
	if id == "" {
		t.anonSeq++
		id = fmt.Sprintf("#%d", t.anonSeq)
	}
	if t.byID == nil {
		t.byID = make(map[string]usage)
	}
	if _, exists := t.byID[id]; !exists {
		t.order = append(t.order, id)
	}
	t.activeID = id
	t.turnStreamEvents = true
	return id
}

func (t *usageTracker) recordStart(id string, u usage) {
	id = t.ensureEntry(id)
	cur := t.byID[id]
	cur.InputTokens = max(cur.InputTokens, u.InputTokens)
	cur.CacheCreationInputTokens = max(cur.CacheCreationInputTokens, u.CacheCreationInputTokens)
	cur.CacheReadInputTokens = max(cur.CacheReadInputTokens, u.CacheReadInputTokens)
	cur.OutputTokens = max(cur.OutputTokens, u.OutputTokens)
	if u.OutputTokensDetails != nil && (cur.OutputTokensDetails == nil || u.OutputTokensDetails.ThinkingTokens >= cur.OutputTokensDetails.ThinkingTokens) {
		cur.OutputTokensDetails = u.OutputTokensDetails
	}
	cur.ThinkingTokens = max(cur.ThinkingTokens, u.ThinkingTokens)
	t.byID[id] = cur
}

func (t *usageTracker) recordDelta(delta usage) {
	id := t.activeID
	if id == "" {
		id = t.ensureEntry("")
	}
	cur := t.byID[id]
	cur.OutputTokens = delta.OutputTokens
	if delta.InputTokens != 0 {
		cur.InputTokens = delta.InputTokens
	}
	if delta.CacheCreationInputTokens != 0 {
		cur.CacheCreationInputTokens = delta.CacheCreationInputTokens
	}
	if delta.CacheReadInputTokens != 0 {
		cur.CacheReadInputTokens = delta.CacheReadInputTokens
	}
	if delta.OutputTokensDetails != nil {
		cur.OutputTokensDetails = delta.OutputTokensDetails
	}
	if delta.ThinkingTokens != 0 {
		cur.ThinkingTokens = delta.ThinkingTokens
	}
	t.byID[id] = cur
}

func (t *usageTracker) recordResult(l outputLine) {
	if !t.turnStreamEvents && l.Usage != nil {
		u := l.Usage.dialog()
		nonZero := u.InputTokens != 0 || u.OutputTokens != 0 || u.CacheReadInputTokens != 0 || u.CacheCreationInputTokens != 0 || u.ReasoningOutputTokens != 0
		if (!l.IsError && l.StartupFailureReason == "") || nonZero {
			if !t.hasResult {
				t.resultFallback, t.hasResult = u, true
			} else {
				t.resultFallback = t.resultFallback.Add(u)
			}
		}
	}
	t.activeID = ""
	t.turnStreamEvents = false
}

func (t *usageTracker) total() (dialog.Usage, bool) {
	if len(t.order) == 0 && !t.hasResult {
		return dialog.Usage{UsageState: dialog.UsageUnavailable}, false
	}
	sum := dialog.Usage{UsageState: dialog.UsageUnavailable}
	for _, id := range t.order {
		sum = sum.Add(t.byID[id].dialog())
	}
	if t.hasResult {
		sum = sum.Add(t.resultFallback)
	}
	return sum, true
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
