// Command claude is a double of the Claude Code CLI for tests, shaped after the recorded exchanges of the real CLI in
// testdata/recorded.jsonl, whose lines it writes with the fields of each answer set. It never calls a model.
//
// It refuses with the status 2 any arguments but "setup-token" and those the engine adapter runs it with, and an
// environment whose names differ from the ones the adapter gives it.
//
// "claude setup-token" adds a line to $CLAUDE_CONFIG_DIR/double/setup-token and prints "Your token: t-1".
//
// "claude -p --input-format stream-json --output-format stream-json --verbose --model <model> --system-prompt <text>
// --tools <tools> --setting-sources "" --strict-mcp-config --disable-slash-commands" followed by
// "--session-id <session>" or "--resume <session>" reads one user message per line of its standard input and exits
// with 0 when the input ends. It keeps the summary and the user messages of each session in
// $CLAUDE_CONFIG_DIR/double/<session>.json, written before a message is answered, so that another process can resume
// the session. "--resume" of a session it does not have reads nothing, writes the recorded result of a session the
// runtime does not have and exits with 1. With a CLAUDE_CODE_OAUTH_TOKEN other than t-1 it answers every message with
// the recorded lines of a signed-out runtime and exits with 1 when the input ends.
//
// In a message the last text block is the text it acts on. A summary block becomes the summary of the session. Every
// earlier block that is neither a summary block nor a history block, and every user message of a history block, is
// recorded as an earlier user message of the session. For a text X it writes an init line, an assistant line with the
// thinking block "thinking: X", an assistant line with the text "echo: X", and a result "echo: X" with the usage 2
// input, 90 cache-written, 8 cache-read and 10 output tokens. Special texts, whose answers also start with "echo: ":
//
//	!history     answers the earlier user messages of the session, joined by "|"
//	!summary     answers the summary of the session, or "none"
//	!usage <n>   answers "!usage <n>" with the input tokens <n> - 98, so that all input is <n>
//	!hold <name> answers only after the test has opened the FIFO $CLAUDE_CONFIG_DIR/double/<name> for writing and
//	             closed it
//	!system      answers the text of --system-prompt
//	!tools       answers the tools of --tools joined by "|", or "none"
//	!model       answers the model of --model
//	!process     answers its process identifier
//	!credentials answers the names, joined by ",", of ANTHROPIC_API_KEY, ANTHROPIC_AUTH_TOKEN and
//	             CLAUDE_CODE_OAUTH_TOKEN that are set
//	!act         writes an assistant line with a tool_use block and no result
//	!cut         ends the result with the stop reason max_tokens
//	!refuse      ends the result with the stop reason refusal
//	!silent      answers an empty result
//	!limit       writes an assistant line with the error rate_limit and a result with is_error
//	!fail        answers a result with is_error and the text "the double failed the call"
//	!exit        exits with 1 and no result
//
// A text whose first line is the summarising instruction answers "summary: " and, joined by "|", the summary of the
// session when it has one, then its earlier user messages. When one of those messages is "!unsummarisable" it answers
// as "!fail" does.
package main

import (
	"bufio"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude double:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

// token is the only token the double accepts.
const token = "t-1"

// environment is the names of the variables the adapter gives every command, and tokenVariable the one it adds for a
// message.
var environment = []string{
	"CLAUDE_CODE_DISABLE_AUTO_MEMORY", "CLAUDE_CONFIG_DIR", "DISABLE_AUTOUPDATER", "DISABLE_AUTO_COMPACT", "HOME", "PATH",
}

const tokenVariable = "CLAUDE_CODE_OAUTH_TOKEN" //nolint:gosec // G101: the name of a variable, not a credential.

func run(args []string) (int, error) {
	state := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "double")
	if slices.Equal(args, []string{"setup-token"}) {
		if err := checkEnvironment(environment); err != nil {
			return 0, err
		}
		return 0, setupToken(state)
	}
	if err := checkEnvironment(append(slices.Clone(environment), tokenVariable)); err != nil {
		return 0, err
	}
	c, err := parseArgs(args)
	if err != nil {
		return 0, err
	}
	c.state = state
	if err := os.MkdirAll(state, 0o700); err != nil {
		return 0, err
	}
	return c.serve(os.Stdin)
}

// checkEnvironment refuses an environment whose names are not want.
func checkEnvironment(want []string) error {
	var names []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		names = append(names, name)
	}
	slices.Sort(names)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		return fmt.Errorf("unexpected environment %q, want the names %q", names, want)
	}
	return nil
}

// setupToken records the call and prints the token, as the real command prints the token it obtained.
func setupToken(state string) error {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(state, "setup-token"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, "setup-token")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, "Your token: "+token)
	return err
}

// cli is one process of the double in its message mode.
type cli struct {
	model, system, tools string
	// session is the session of the process; resume says whether it was resumed.
	session string
	resume  bool
	state   string
}

// parseArgs reads the arguments of the message mode, in their order.
func parseArgs(args []string) (*cli, error) {
	want := []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--model", "", "--system-prompt",
		"", "--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands", "", "",
	}
	if len(args) != len(want) {
		return nil, fmt.Errorf("unexpected arguments %q", args)
	}
	c := &cli{model: args[7], system: args[9], tools: args[11], session: args[17]}
	for _, n := range []int{7, 9, 11, 17} {
		want[n] = args[n]
	}
	switch args[16] {
	case "--resume":
		c.resume = true
		want[16] = args[16]
	case "--session-id":
		want[16] = args[16]
	}
	if !slices.Equal(args, want) || c.model == "" || c.session == "" {
		return nil, fmt.Errorf("unexpected arguments %q", args)
	}
	return c, nil
}

// serve answers every line of in and returns the exit status.
func (c *cli) serve(in io.Reader) (int, error) {
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 64<<20)
	s, found, err := c.load()
	if err != nil {
		return 0, err
	}
	if c.resume && !found {
		return 1, c.writeRecorded("a session the runtime does not have")
	}
	signedIn := os.Getenv(tokenVariable) == token
	for lines.Scan() {
		texts, err := userTexts(lines.Bytes())
		if err != nil {
			return 0, err
		}
		if !signedIn {
			if err := c.writeRecorded("a signed-out runtime"); err != nil {
				return 0, err
			}
			continue
		}
		if s, err = c.answer(s, texts); err != nil {
			return 0, err
		}
	}
	if err := lines.Err(); err != nil {
		return 0, err
	}
	if !signedIn {
		return 1, nil
	}
	return 0, nil
}

// userTexts returns the texts of the text blocks of a user message line.
func userTexts(line []byte) ([]string, error) {
	var msg struct {
		Type    string `json:"type"`
		Message struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
		ParentToolUseID *string `json:"parent_tool_use_id"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(line)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&msg); err != nil {
		return nil, fmt.Errorf("input line %s: %w", line, err)
	}
	if msg.Type != "user" || msg.Message.Role != "user" || msg.ParentToolUseID != nil || len(msg.Message.Content) == 0 {
		return nil, fmt.Errorf("input line %s is not a user message", line)
	}
	var texts []string
	for _, b := range msg.Message.Content {
		if b.Type != "text" {
			return nil, fmt.Errorf("input line %s has a block of the type %s", line, b.Type)
		}
		texts = append(texts, b.Text)
	}
	return texts, nil
}

// historyMessage matches one message of a history block.
var historyMessage = regexp.MustCompile(`(?s)<message role="(user|assistant)">(.*?)</message>`)

// summaryBlock matches a summary block.
var summaryBlock = regexp.MustCompile(`(?s)^<conversation_summary>\n(.*)\n</conversation_summary>$`)

// instruction is the first line of the summarising instruction.
const instruction = "Summarise the conversation above."

// session is what the double keeps of a session.
type session struct {
	Summary  string   `json:"summary"`
	Messages []string `json:"messages"`
}

// record adds the texts before the last one of a message to the session.
func (s *session) record(texts []string) {
	for _, text := range texts {
		if m := summaryBlock.FindStringSubmatch(text); m != nil {
			s.Summary = m[1]
			continue
		}
		if !strings.HasPrefix(text, "<conversation_history>") {
			s.Messages = append(s.Messages, text)
			continue
		}
		for _, m := range historyMessage.FindAllStringSubmatch(text, -1) {
			if m[1] == "user" {
				s.Messages = append(s.Messages, m[2])
			}
		}
	}
}

func (c *cli) path() string {
	return filepath.Join(c.state, c.session+".json")
}

// load returns the kept session and whether there is one.
func (c *cli) load() (session, bool, error) {
	s := session{Messages: []string{}}
	data, err := os.ReadFile(c.path())
	if errors.Is(err, fs.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	return s, true, json.Unmarshal(data, &s)
}

func (c *cli) save(s session) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(c.path(), data, 0o600)
}

// reply is the answer to a text.
type reply struct {
	text string
	// input is the number of input tokens the result reports outside the cache.
	input int64
	// stop is the stop reason of the result.
	stop string
	// failed marks a result with is_error.
	failed bool
	// limited marks the answer of a reached usage limit.
	limited bool
}

// answer records the message in the session, writes the lines of its answer and returns the session.
func (c *cli) answer(s session, texts []string) (session, error) {
	last := len(texts) - 1
	text := texts[last]
	s.record(texts[:last])
	before := s.Messages
	s.Messages = append(slices.Clone(before), text)
	if err := c.save(s); err != nil {
		return s, err
	}
	if err := c.write("a new session", 0, func(line map[string]any) { line["model"] = c.model }); err != nil {
		return s, err
	}
	if err := c.assistant(map[string]any{"type": "thinking", "thinking": "thinking: " + text, "signature": "double"}); err != nil {
		return s, err
	}
	r, err := c.act(text, s.Summary, before)
	if err != nil || r == nil {
		return s, err
	}
	return s, c.result(*r)
}

// act acts on the text and returns the answer, or nil when it ends without a result.
func (c *cli) act(text, summary string, before []string) (*reply, error) {
	r := &reply{text: "echo: " + text, input: 2, stop: "end_turn"}
	if first, _, _ := strings.Cut(text, "\n"); first == instruction {
		parts := before
		if summary != "" {
			parts = append([]string{summary}, before...)
		}
		if slices.Contains(parts, "!unsummarisable") {
			return failed(), nil
		}
		r.text = "summary: " + strings.Join(parts, "|")
		return r, nil
	}
	switch {
	case text == "!history":
		r.text = "echo: " + strings.Join(before, "|")
	case text == "!summary":
		r.text = "echo: " + cmp.Or(summary, "none")
	case strings.HasPrefix(text, "!usage "):
		n, err := strconv.ParseInt(strings.TrimPrefix(text, "!usage "), 10, 64)
		if err != nil {
			return nil, err
		}
		r.input = n - 98
	case strings.HasPrefix(text, "!hold "):
		if err := hold(filepath.Join(c.state, strings.TrimPrefix(text, "!hold "))); err != nil {
			return nil, err
		}
	case text == "!exit":
		os.Exit(1)
	case text == "!act":
		return nil, c.assistant(map[string]any{"type": "tool_use", "id": "toolu_double", "name": "Bash", "input": map[string]any{"command": "echo hi"}})
	default:
		return c.special(r, text)
	}
	return r, nil
}

// special answers the texts that need neither the session nor an input of the test.
func (c *cli) special(r *reply, text string) (*reply, error) {
	switch text {
	case "!system":
		r.text = "echo: " + c.system
	case "!tools":
		r.text = "echo: " + cmp.Or(strings.ReplaceAll(c.tools, ",", "|"), "none")
	case "!model":
		r.text = "echo: " + c.model
	case "!process":
		r.text = "echo: " + strconv.Itoa(os.Getpid())
	case "!credentials":
		var set []string
		for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", tokenVariable} {
			if _, ok := os.LookupEnv(name); ok {
				set = append(set, name)
			}
		}
		r.text = "echo: " + strings.Join(set, ",")
	case "!cut":
		r.stop = "max_tokens"
	case "!refuse":
		r.stop = "refusal"
	case "!silent":
		r.text = ""
	case "!limit":
		return &reply{text: "You've hit your limit", stop: "stop_sequence", failed: true, limited: true}, nil
	case "!fail":
		return failed(), nil
	}
	return r, nil
}

// failed is the answer of a call the CLI failed.
func failed() *reply {
	return &reply{text: "the double failed the call", stop: "end_turn", failed: true}
}

// result writes the lines of the answer after its thinking block: the text or the error, and the result.
func (c *cli) result(r reply) error {
	switch {
	case r.limited:
		err := c.write("a signed-out runtime", 1, func(line map[string]any) {
			line["error"] = "rate_limit"
			line["api_error"] = "rate_limit"
			message := line["message"].(map[string]any) //nolint:errcheck // the recorded shape.
			message["content"] = []any{map[string]any{"type": "text", "text": r.text}}
		})
		if err != nil {
			return err
		}
	case r.text != "" && !r.failed:
		if err := c.assistant(map[string]any{"type": "text", "text": r.text}); err != nil {
			return err
		}
	}
	return c.write("a new session", 3, func(line map[string]any) {
		line["result"] = r.text
		line["stop_reason"] = r.stop
		line["is_error"] = r.failed
		usage := line["usage"].(map[string]any) //nolint:errcheck // the recorded shape.
		maps.Copy(usage, map[string]any{
			"input_tokens": r.input, "cache_creation_input_tokens": 90, "cache_read_input_tokens": 8, "output_tokens": 10,
		})
	})
}

// assistant writes an assistant line with the one content block.
func (c *cli) assistant(block map[string]any) error {
	return c.write("a new session", 1, func(line map[string]any) {
		message := line["message"].(map[string]any) //nolint:errcheck // the recorded shape.
		message["content"] = []any{block}
		message["model"] = c.model
	})
}

// recorded holds the recorded exchanges, one object per line with the name of the exchange.
//
//go:embed testdata/recorded.jsonl
var recorded string

// exchange returns the recorded lines of the exchange, decoded.
func exchange(name string) ([]map[string]any, error) {
	var out []map[string]any
	for line := range strings.Lines(recorded) {
		var entry struct {
			Exchange string         `json:"exchange"`
			Stdout   map[string]any `json:"stdout"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, err
		}
		if entry.Exchange == name {
			out = append(out, entry.Stdout)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no recorded exchange %q", name)
	}
	return out, nil
}

// write writes the recorded line n of the exchange with the session of the process, after set has changed it.
func (c *cli) write(name string, n int, set func(map[string]any)) error {
	lines, err := exchange(name)
	if err != nil {
		return err
	}
	line := lines[n]
	line["session_id"] = c.session
	set(line)
	return writeLine(line)
}

// writeRecorded writes every recorded line of the exchange with the session of the process.
func (c *cli) writeRecorded(name string) error {
	lines, err := exchange(name)
	if err != nil {
		return err
	}
	for _, line := range lines {
		line["session_id"] = c.session
		if err := writeLine(line); err != nil {
			return err
		}
	}
	return nil
}

func writeLine(line map[string]any) error {
	data, err := json.Marshal(line)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(data, '\n'))
	return err
}

// hold blocks until the test has opened the FIFO at path for writing and closed it.
func hold(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, f)
	return errors.Join(err, f.Close())
}
