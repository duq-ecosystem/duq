// Command antigravity is a double of the Antigravity CLI for tests, shaped after the recorded session of the real runtime in
// testdata/recorded.jsonl. It never calls a model.
//
// "agy login --no-browser" prints "signed in", creates the file signed-in in $HOME and exits. "agy login --status"
// exits with 0 when that file exists and with 1 otherwise.
//
// "agy acp --cli_dir_name=<dir> --agent <name> --include-default-customizations=false" is an Agent Client Protocol
// server on standard input and output. It reads the agent file $HOME/.gemini/config/agents/<name>.md at start. It
// keeps the summary and the user messages of each session in $HOME/double/<session>.json, written before a prompt is
// answered, so that another process can load the session. While the file signed-in is absent from $HOME it answers
// session/new and session/load with the error of the real runtime, -32000 "Authentication required".
//
// In a prompt the last text block is the message it acts on. A summary block becomes the summary of the session.
// Every earlier block that is neither a summary block nor a history block, and every user message of a history block,
// is recorded as an earlier user message of the session. For a message X it streams the thought "thinking: X" and
// answers "echo: X" in two text chunks, with the usage 100 and 10. Special messages, whose answers also start with
// "echo: ":
//
//	!history     answers the earlier user messages of the session, joined by "|"
//	!summary     answers the summary of the session, or "none"
//	!usage <n>   answers "!usage <n>" with the usage <n> and 10
//	!hold <name> answers only after the test has opened the FIFO $HOME/double/<name> for writing and closed it
//	!act         asks permission for a tool when its settings say "toolPermission": "strict", and like the real
//	             runtime ends the turn without text when the answer is the option "deny"; answers "allowed" otherwise
//	!cut         ends the answer with the stop reason max_tokens
//	!refuse      ends the answer with the stop reason refusal
//	!silent      ends the turn without text
//	!fail        answers the prompt with a JSON-RPC error
//	!exit        exits with status 3
//	!system      answers the text after "# Instructions" of its agent file
//	!tools       answers the entries of "tools" of its agent file joined by "|", or "none"
//	!account     answers "signed in" when the file signed-in exists in $HOME, otherwise "signed out"
//	!model       answers the model last set in a session of the process
//
// A message whose first line is the summarising instruction answers "summary: " and, joined by "|", the summary of
// the session when it has one, then its earlier user messages, with the usage 100 and 10. When one of those messages
// is "!unsummarisable" it fails the prompt as "!fail" does; when one is "!blank" it answers with an empty text.
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/coder/acp-go-sdk"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "antigravity double:", err)
		os.Exit(2)
	}
}

func run(args []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if slices.Equal(args, []string{"login", "--status"}) {
		if !signedIn(home) {
			os.Exit(1)
		}
		return nil
	}
	if slices.Equal(args, []string{"login", "--no-browser"}) {
		if _, err := fmt.Fprintln(os.Stdout, "signed in"); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(home, "signed-in"), nil, 0o600)
	}
	if len(args) == 0 || args[0] != "acp" {
		return fmt.Errorf("unexpected arguments %q", args)
	}
	flags := flag.NewFlagSet("acp", flag.ContinueOnError)
	cliDir := flags.String("cli_dir_name", "", "")
	agentName := flags.String("agent", "", "")
	customizations := flags.Bool("include-default-customizations", true, "")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 || *cliDir == "" || *agentName == "" || *customizations {
		return fmt.Errorf("unexpected arguments %q", args)
	}
	file, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "agents", *agentName+".md"))
	if err != nil {
		return err
	}
	state := filepath.Join(home, "double")
	if err := os.MkdirAll(state, 0o700); err != nil {
		return err
	}
	a := &agent{home: home, cliDir: *cliDir, state: state, file: string(file)}
	a.conn = acp.NewAgentSideConnection(a, os.Stdout, os.Stdin)
	<-a.conn.Done()
	return nil
}

// signedIn reports whether the file signed-in exists in home.
func signedIn(home string) bool {
	_, err := os.Stat(filepath.Join(home, "signed-in"))
	return err == nil
}

// errSignedOut is the answer of the real runtime to a session request while it is signed out.
var errSignedOut = acp.NewRequestError(-32000, "Authentication required", nil)

type agent struct {
	home   string
	cliDir string
	state  string
	// file is the agent file read at start.
	file string
	// model is the model last set in a session of the process.
	model string
	conn  *acp.AgentSideConnection
}

var (
	_ acp.Agent       = (*agent)(nil)
	_ acp.AgentLoader = (*agent)(nil)
)

func (a *agent) Initialize(context.Context, acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{
		ProtocolVersion:   acp.ProtocolVersionNumber,
		AgentCapabilities: acp.AgentCapabilities{LoadSession: true},
		AgentInfo:         &acp.Implementation{Name: "Antigravity ACP Server", Version: "double"},
		AuthMethods:       []acp.AuthMethod{},
	}, nil
}

func (a *agent) NewSession(_ context.Context, _ acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	if !signedIn(a.home) {
		return acp.NewSessionResponse{}, errSignedOut
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return acp.NewSessionResponse{}, err
	}
	id := hex.EncodeToString(b)
	if err := a.save(id, session{Messages: []string{}}); err != nil {
		return acp.NewSessionResponse{}, err
	}
	return acp.NewSessionResponse{SessionId: acp.SessionId(id)}, nil
}

// LoadSession replays the stored history as session updates before it answers, as the real runtime does.
func (a *agent) LoadSession(ctx context.Context, params acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	if !signedIn(a.home) {
		return acp.LoadSessionResponse{}, errSignedOut
	}
	s, err := a.load(string(params.SessionId))
	if err != nil {
		return acp.LoadSessionResponse{}, err
	}
	for _, m := range s.Messages {
		for _, u := range []acp.SessionUpdate{acp.UpdateUserMessageText(m), acp.UpdateAgentMessageText("echo: " + m)} {
			if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: params.SessionId, Update: u}); err != nil {
				return acp.LoadSessionResponse{}, err
			}
		}
	}
	return acp.LoadSessionResponse{}, nil
}

func (a *agent) SetSessionConfigOption(_ context.Context, params acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	if params.ValueId == nil || params.ValueId.ConfigId != "model" || params.ValueId.Value == "" {
		return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"error": "only the model can be set"})
	}
	if _, err := a.load(string(params.ValueId.SessionId)); err != nil {
		return acp.SetSessionConfigOptionResponse{}, err
	}
	a.model = string(params.ValueId.Value)
	return acp.SetSessionConfigOptionResponse{}, nil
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

// record adds what a prompt carries before its last block to the session.
func (s *session) record(blocks []acp.ContentBlock) {
	for _, b := range blocks {
		text := b.Text.Text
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

// reply is the answer to a prompt.
type reply struct {
	text string
	// input is the number of input tokens the call reports.
	input int64
	// stop is the stop reason of the turn; empty is end_turn.
	stop acp.StopReason
}

func (a *agent) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	id := string(params.SessionId)
	for _, b := range params.Prompt {
		if b.Text == nil {
			return acp.PromptResponse{}, acp.NewInvalidParams(map[string]any{"error": "the double takes text blocks only"})
		}
	}
	if len(params.Prompt) == 0 {
		return acp.PromptResponse{}, acp.NewInvalidParams(map[string]any{"error": "the prompt is empty"})
	}
	last := len(params.Prompt) - 1
	text := params.Prompt[last].Text.Text
	s, err := a.load(id)
	if err != nil {
		return acp.PromptResponse{}, err
	}
	s.record(params.Prompt[:last])
	before := s.Messages
	s.Messages = append(slices.Clone(before), text)
	if err := a.save(id, s); err != nil {
		return acp.PromptResponse{}, err
	}
	if err := a.update(ctx, id, acp.UpdateAgentThoughtText("thinking: "+text)); err != nil {
		return acp.PromptResponse{}, err
	}
	if first, _, _ := strings.Cut(text, "\n"); first == instruction {
		return a.summarise(ctx, id, s.Summary, before)
	}
	answer, err := a.act(ctx, id, text, s.Summary, before)
	if err != nil || answer == nil {
		return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, err
	}
	return a.answer(ctx, id, reply{text: "echo: " + answer.text, input: answer.input, stop: answer.stop})
}

// summarise answers the summarising instruction from the summary and the earlier user messages of the session.
func (a *agent) summarise(ctx context.Context, id, summary string, before []string) (acp.PromptResponse, error) {
	parts := before
	if summary != "" {
		parts = append([]string{summary}, before...)
	}
	switch {
	case slices.Contains(parts, "!unsummarisable"):
		return acp.PromptResponse{}, acp.NewInternalError(map[string]any{"error": "the double failed the prompt"})
	case slices.Contains(parts, "!blank"):
		return a.answer(ctx, id, reply{input: 100})
	}
	return a.answer(ctx, id, reply{text: "summary: " + strings.Join(parts, "|"), input: 100})
}

// act acts on the message text and returns the answer, or nil when the turn ends without text.
func (a *agent) act(ctx context.Context, id, text, summary string, before []string) (*reply, error) {
	answer := reply{text: text, input: 100}
	switch {
	case text == "!history":
		answer.text = strings.Join(before, "|")
	case text == "!summary":
		answer.text = cmp.Or(summary, "none")
	case strings.HasPrefix(text, "!usage "):
		n, err := strconv.ParseInt(strings.TrimPrefix(text, "!usage "), 10, 64)
		if err != nil {
			return nil, err
		}
		answer.input = n
	case strings.HasPrefix(text, "!hold "):
		if err := a.hold(strings.TrimPrefix(text, "!hold ")); err != nil {
			return nil, err
		}
	case text == "!act":
		allowed, err := a.useTool(ctx, id)
		if err != nil || !allowed {
			return nil, err
		}
		answer.text = "allowed"
	case text == "!cut":
		answer.stop = acp.StopReasonMaxTokens
	case text == "!refuse":
		answer.stop = acp.StopReasonRefusal
	case text == "!silent":
		return nil, nil
	case text == "!fail":
		return nil, acp.NewInternalError(map[string]any{"error": "the double failed the prompt"})
	case text == "!exit":
		os.Exit(3)
	case text == "!system":
		_, answer.text, _ = strings.Cut(a.file, "# Instructions\n")
	case text == "!tools":
		answer.text = a.tools()
	case text == "!model":
		answer.text = a.model
	case text == "!account":
		answer.text = "signed out"
		if signedIn(a.home) {
			answer.text = "signed in"
		}
	}
	return &answer, nil
}

// tools returns the entries of the line "tools: [...]" of the agent file joined by "|", or "none".
func (a *agent) tools() string {
	for line := range strings.Lines(a.file) {
		list, ok := strings.CutPrefix(strings.TrimSpace(line), "tools: ")
		if !ok {
			continue
		}
		list = strings.Trim(list, "[]")
		if list == "" {
			return "none"
		}
		var names []string
		for name := range strings.SplitSeq(list, ",") {
			names = append(names, strings.Trim(strings.TrimSpace(name), `"`))
		}
		return strings.Join(names, "|")
	}
	return "none"
}

// answer sends the text of r as two chunks and ends the turn with the stop reason and the usage of r and 10 output
// tokens.
func (a *agent) answer(ctx context.Context, id string, r reply) (acp.PromptResponse, error) {
	half := strings.Index(r.text, " ") + 1
	for _, chunk := range []string{r.text[:half], r.text[half:]} {
		if err := a.update(ctx, id, acp.UpdateAgentMessageText(chunk)); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return acp.PromptResponse{
		StopReason: cmp.Or(r.stop, acp.StopReasonEndTurn),
		Usage:      &acp.Usage{InputTokens: r.input, OutputTokens: 10, TotalTokens: r.input + 10},
	}, nil
}

func (a *agent) update(ctx context.Context, id string, u acp.SessionUpdate) error {
	return a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: acp.SessionId(id), Update: u})
}

// hold blocks until the test has opened the FIFO name for writing and closed it.
func (a *agent) hold(name string) error {
	f, err := os.Open(filepath.Join(a.state, name))
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, f)
	return errors.Join(err, f.Close())
}

// useTool uses a tool. With "toolPermission": "strict" in its settings it first asks permission with the two options
// of the real runtime and reports whether the answer allowed the tool; without it, the tool runs unasked.
func (a *agent) useTool(ctx context.Context, id string) (bool, error) {
	var settings struct {
		ToolPermission string `json:"toolPermission"`
	}
	data, err := os.ReadFile(filepath.Join(a.home, ".gemini", "antigravity-cli", a.cliDir, "settings.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, nil
	case err != nil:
		return false, err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return false, err
	}
	if settings.ToolPermission != "strict" {
		return true, nil
	}
	resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: acp.SessionId(id),
		ToolCall: acp.ToolCallUpdate{
			ToolCallId: "call_1",
			Title:      acp.PatchSet("echo hi"),
			Kind:       acp.PatchSet(acp.ToolKindExecute),
			Status:     acp.PatchSet(acp.ToolCallStatusPending),
		},
		Options: []acp.PermissionOption{
			{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
			{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
		},
	})
	if err != nil {
		return false, err
	}
	return resp.Outcome.Selected != nil && resp.Outcome.Selected.OptionId == "allow", nil
}

func (a *agent) path(id string) string {
	return filepath.Join(a.state, id+".json")
}

// load returns the stored session id, or the error of the real runtime for a session it does not know.
func (a *agent) load(id string) (session, error) {
	var s session
	data, err := os.ReadFile(a.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return s, acp.NewRequestError(-32002, "Session not found: "+id, nil)
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}

func (a *agent) save(id string, s session) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(a.path(id), data, 0o600)
}

func (a *agent) Authenticate(context.Context, acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, acp.NewMethodNotFound(acp.AgentMethodAuthenticate)
}

func (a *agent) Logout(context.Context, acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, acp.NewMethodNotFound(acp.AgentMethodLogout)
}

func (a *agent) Cancel(context.Context, acp.CancelNotification) error {
	return nil
}

func (a *agent) CloseSession(context.Context, acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionClose)
}

func (a *agent) DeleteSession(context.Context, acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionDelete)
}

func (a *agent) ListSessions(context.Context, acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionList)
}

func (a *agent) ResumeSession(context.Context, acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionResume)
}

func (a *agent) SetSessionMode(context.Context, acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionSetMode)
}
