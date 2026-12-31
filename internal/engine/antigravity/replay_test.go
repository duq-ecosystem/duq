package antigravity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// recorded is one line of a recording under testdata, after the line that names the runtime's version: a message of
// the Agent Client Protocol as the adapter (duq) or the runtime wrote it on production, or, to the bridge, the call of
// a tool the runtime made through Duq's MCP server.
type recorded struct {
	From    string          `json:"from"`
	To      string          `json:"to"`
	Message json.RawMessage `json:"message"`
}

// frame is what a replay reads of a JSON-RPC message.
type frame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		McpServers []acp.McpServer    `json:"mcpServers"`
		Prompt     []acp.ContentBlock `json:"prompt"`
		Name       string             `json:"name"`
		Arguments  json.RawMessage    `json:"arguments"`
	} `json:"params"`
}

// replay is the runtime of a test that says what the real runtime said in a recording, line by line: it expects of the
// adapter the requests of the recording, by identifier and method, and its answers whole, writes the runtime's lines,
// and calls a tool through the bridge where the runtime did.
type replay struct {
	lines  []recorded
	bridge *processtest.Bridge
	tools  *toolstest.Memory
	// joining, when it is set, is the messages that join the step: each prompt after the first is one.
	joining chan dialog.Message
	// kept is an answer of the adapter that came before the request the recording holds before it.
	kept json.RawMessage

	mu      sync.Mutex
	prompts [][]acp.ContentBlock
}

// replayed returns an engine whose runtime is the recording named name, with the provider of the tools the recordings
// call.
func replayed(t *testing.T, name string) (*Engine, *replay) {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name+".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	r := &replay{bridge: &processtest.Bridge{}, tools: toolstest.New()}
	lines := json.NewDecoder(bytes.NewReader(data))
	var version struct {
		Version string `json:"version"`
	}
	if err := lines.Decode(&version); err != nil || version.Version == "" {
		t.Fatalf("the first line of the recording %s names the runtime's version %q, %v", name, version.Version, err)
	}
	for lines.More() {
		var line recorded
		if err := lines.Decode(&line); err != nil {
			t.Fatal(err)
		}
		r.lines = append(r.lines, line)
	}
	for _, tool := range []string{"connectors_list", "tool_call", "ask_wiki_question"} {
		r.tools.Add(tools.Tool{Name: tool}, func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "result of " + tool}, nil
		})
	}
	log := slog.New(slog.DiscardHandler)
	e := newEngine(adapter.Config{Model: "model", Timeout: time.Minute, Log: log, Place: adapter.Place{Command: "/runtime/agy", Dir: t.TempDir()}}, r.bridge.Listen)
	e.Start = processtest.Spawn(func([]string, []string) *process.Process {
		input, toRuntime := io.Pipe()
		proc, out := processtest.Awaiting(log, toRuntime)
		played := make(chan struct{})
		go func() {
			defer close(played)
			if err := r.play(t.Context(), input, out); err != nil {
				t.Errorf("replaying the recording %s: %v", name, errors.Join(err, out.Close()))
			}
		}()
		t.Cleanup(func() {
			if err := toRuntime.Close(); err != nil {
				t.Errorf("closing the runtime's input: %v", err)
			}
			<-played
		})
		return proc
	})
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return e, r
}

// play plays the recording to the adapter, whose messages arrive on input, through out, and then reads the input to
// its end; a message of the adapter that is not the recording's is an error.
func (r *replay) play(ctx context.Context, input io.Reader, out io.Writer) error {
	sent := json.NewDecoder(input)
	var servers []acp.McpServer
	for _, line := range r.lines {
		var want frame
		if err := json.Unmarshal(line.Message, &want); err != nil {
			return err
		}
		switch {
		case line.From == "duq":
			if want.Method == acp.AgentMethodSessionPrompt && r.joining != nil && len(r.sent()) > 0 {
				r.joining <- dialog.TextMessage(dialog.User, want.Params.Prompt[0].Text.Text)
			}
			message, got, err := r.next(sent, want)
			if err != nil {
				return err
			}
			if string(got.ID) != string(want.ID) || got.Method != want.Method || want.Method == "" && !sameJSON(message, line.Message) {
				return fmt.Errorf("the adapter sent %s; the recording holds %s", message, line.Message)
			}
			if got.Params.McpServers != nil {
				servers = got.Params.McpServers
			}
			if got.Method == acp.AgentMethodSessionPrompt {
				r.mu.Lock()
				r.prompts = append(r.prompts, got.Params.Prompt)
				r.mu.Unlock()
			}
		case line.To == "bridge":
			if err := r.call(ctx, servers, want.Params.Name, want.Params.Arguments); err != nil {
				return err
			}
		default:
			if _, err := out.Write(append(line.Message, '\n')); err != nil {
				return err
			}
		}
	}
	if r.kept != nil {
		return fmt.Errorf("the adapter sent %s; the recording holds no such message", r.kept)
	}
	_, err := io.Copy(io.Discard, io.MultiReader(sent.Buffered(), input))
	return err
}

// next returns the adapter's next message, for the message want of the recording. The adapter answers a request of the
// runtime apart from the requests it sends, so an answer that comes before the request want is kept for its own turn.
func (r *replay) next(sent *json.Decoder, want frame) (json.RawMessage, frame, error) {
	message := r.kept
	r.kept = nil
	for {
		if message == nil {
			if err := sent.Decode(&message); err != nil {
				return nil, frame{}, err
			}
		}
		var got frame
		if err := json.Unmarshal(message, &got); err != nil {
			return nil, frame{}, err
		}
		if got.Method != "" || want.Method == "" || r.kept != nil {
			return message, got, nil
		}
		r.kept, message = message, nil
	}
}

// call calls the tool as the runtime did, through Duq's server as the adapter's session request named it.
func (r *replay) call(ctx context.Context, servers []acp.McpServer, name string, arguments json.RawMessage) error {
	if len(servers) != 1 || servers[0].Http == nil || len(servers[0].Http.Headers) != 1 {
		return errors.New("the session request names no server of Duq")
	}
	session, err := r.bridge.Connect(ctx, servers[0].Http.Url, servers[0].Http.Headers[0].Value)
	if err != nil {
		return err
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	return errors.Join(err, session.Close())
}

// sent returns the prompts the adapter has sent the runtime.
func (r *replay) sent() [][]acp.ContentBlock {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prompts
}

// texts returns the texts of the blocks of the prompts.
func texts(prompts ...[]acp.ContentBlock) []string {
	var out []string
	for _, prompt := range prompts {
		for _, block := range prompt {
			out = append(out, block.Text.Text)
		}
	}
	return out
}

// sameJSON reports whether a and b hold the same JSON value.
func sameJSON(a, b json.RawMessage) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

// whole is the block a fresh session is given of conversation: its earlier messages, an empty line and its last
// message; next is the block a kept session is given: its last message.
var (
	whole = acp.TextBlock("<conversation_history>\n<message role=\"user\">hi</message>\n<message role=\"assistant\">hello</message>\n</conversation_history>\n\nnext")
	next  = acp.TextBlock("next")
)

// Pipeline: A recorded answer of the Antigravity runtime is the reply.
// Pipeline: A recorded session the runtime lost is built from the context.
// Pipeline: A recorded tool call of the Antigravity runtime is allowed and counted apart from the call after it.
// Pipeline: The Antigravity engine reports its last model call and not the prompt's sum.
// Pipeline: the Antigravity runtime's cache reads become the cache count.
// Pipeline: the Antigravity runtime's input excludes its cache, and the call's input includes it.
// Pipeline: an Antigravity usage without cache reads reports none.
func TestARecordedPromptOfTheRuntimeIsAnswered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		// recording is a prompt of one model call in a new session, in a session a new process loads, in a session the
		// runtime has lost, and one of two model calls with a tool of Duq between them.
		recording, session string
		want               engine.Reply
		called             []toolstest.Call
		prompt             []acp.ContentBlock
	}{
		{
			recording: "answer", prompt: []acp.ContentBlock{whole},
			want: engine.Reply{Message: engine.Message(false, "", "ready"), Usage: dialog.Usage{InputTokens: 48804, OutputTokens: 57, ReasoningOutputTokens: 55}, Session: "d65dcf9f-fb00-4872-ad00-f3e7d6359d40"},
		},
		{
			recording: "load", session: "a475c888-121f-4d1b-aa70-515a235c0ef1", prompt: []acp.ContentBlock{next},
			want: engine.Reply{
				Message: engine.Message(false, "", "Paris"), Usage: dialog.Usage{InputTokens: 49221, OutputTokens: 100, CacheReadInputTokens: 46857, ReasoningOutputTokens: 98},
				Session: "a475c888-121f-4d1b-aa70-515a235c0ef1",
			},
		},
		{
			recording: "lost", session: "d65dcf9f-fb00-4872-ad00-f3e7d6359d40", prompt: []acp.ContentBlock{whole},
			want: engine.Reply{
				Message: engine.Message(true, "Ambiguity in the prompt creates two distinct interpretations: repeating the previous word or outputting the literal term specified. "+
					"Comparing structural patterns across the interaction history clarifies that the instruction targets the specific token requested previously. "+
					"Yielding the exact word matching that contextual pattern.\n\n", "again"),
				Usage: dialog.Usage{InputTokens: 48851, OutputTokens: 542, ReasoningOutputTokens: 540}, Session: "56cfe48e-2f36-4751-bca1-9dbe8121751a",
			},
		},
		{
			recording: "tool", session: "0bdc392c-7c33-4b28-ba3c-477b08cbd452", prompt: []acp.ContentBlock{next},
			called: []toolstest.Call{{Name: "connectors_list", Arguments: json.RawMessage(`{}`)}},
			want: engine.Reply{
				Message: dialog.Message{Role: dialog.Assistant, Parts: append(dialog.ToolCalled("", "connectors_list", json.RawMessage(`{}`), "result of connectors_list", false), dialog.Part{
					Type: dialog.Text,
					Content: "Connected servers:\n\n- **context7** — Context7 (`https://mcp.context7.com/mcp`)\n  - `resolve-library-id`: free\n  - `query-docs`: free\n" +
						"- **deepwiki** — DeepWiki (`https://mcp.deepwiki.com/mcp`)\n  - `ask_wiki_question`: asks\n  - `read_wiki_contents`: asks\n  - `read_wiki_structure`: asks\n\nready",
				})},
				Usage: dialog.Usage{InputTokens: 98949, OutputTokens: 191, CacheReadInputTokens: 94284, ReasoningOutputTokens: 62}, Session: "0bdc392c-7c33-4b28-ba3c-477b08cbd452",
			},
		},
	} {
		t.Run(c.recording, func(t *testing.T) {
			t.Parallel()
			e, r := replayed(t, c.recording)
			req := conversation
			req.Session, req.Tools = c.session, r.tools
			reply, err := e.Step(t.Context(), req)
			for i := range reply.Message.Parts {
				reply.Message.Parts[i].ID = ""
			}
			if err != nil || !reflect.DeepEqual(reply, c.want) {
				t.Errorf("Step on the recording = %+v, %v; want %+v, nil", reply, err, c.want)
			}
			if called := r.tools.Calls(); len(called) != len(c.called) || len(called) == 1 && !reflect.DeepEqual(called, c.called) {
				t.Errorf("Step on the recording called the tools %+v; want %+v", called, c.called)
			}
			if !reflect.DeepEqual(r.sent(), [][]acp.ContentBlock{c.prompt}) {
				t.Errorf("Step on the recording prompted the runtime with %q; want %q", texts(r.sent()...), texts(c.prompt))
			}
		})
	}
}

// Pipeline: A recorded tool call that waits for the owner is answered, and so is the prompt after the approval.
func TestARecordedToolCallAndThePromptAfterItAreAnswered(t *testing.T) {
	t.Parallel()
	e, r := replayed(t, "card")
	req := conversation
	req.Session, req.Tools = "0bdc392c-7c33-4b28-ba3c-477b08cbd452", r.tools
	asked, askedErr := e.Step(t.Context(), req)
	answered, answeredErr := e.Step(t.Context(), req)

	arguments := json.RawMessage(`{"arguments":{"question":"What is this repository about?","repoName":"golang/example"},"name":"deepwiki_ask_wiki_question"}`)
	usages := []dialog.Usage{asked.Usage, answered.Usage}
	want := []dialog.Usage{
		{InputTokens: 100021, OutputTokens: 208, CacheReadInputTokens: 95363, ReasoningOutputTokens: 123},
		{InputTokens: 50372, OutputTokens: 210, CacheReadInputTokens: 48069, ReasoningOutputTokens: 137},
	}
	if err := errors.Join(askedErr, answeredErr); err != nil || !reflect.DeepEqual(usages, want) || len(r.tools.Calls()) != 1 || !sameJSON(r.tools.Calls()[0].Arguments, arguments) {
		t.Fatalf("two steps on the recording reported %+v, %v and called %+v; want %+v, nil and tool_call with %s", usages, err, r.tools.Calls(), want, arguments)
	}
	if !reflect.DeepEqual(r.sent(), [][]acp.ContentBlock{{next}, {next}}) {
		t.Errorf("two steps in one session prompted the runtime with %q; want the last message of each", texts(r.sent()...))
	}
	if asked.Message.Text() != "I've requested that from DeepWiki — tap the confirmation card so it can run." || !asked.Message.HasToolParts() ||
		!strings.HasPrefix(answered.Message.Text(), "According to DeepWiki, `golang/example` is a collection of Go programs") || answered.Message.HasToolParts() {
		t.Errorf("two steps on the recording replied %+v and %+v; want the tool call with the text after it, then the answer alone", asked.Message, answered.Message)
	}
}

// Pipeline: A recorded prompt sent during a tool is answered once.
// Pipeline: A recorded prompt sent during an answer continues it.
// Pipeline: A recorded prompt the runtime refuses leaves the step to the first.
// Pipeline: The counts that begin anew after a replaced prompt are the last model call's.
func TestARecordedMessageThatJoinsAStepIsReadAndCounted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		recording, begins, ends string
		joined                  int
		usage                   dialog.Usage
	}{
		{
			recording: "joined-tool", joined: 1, begins: "The React reconciler compares", ends: "before committing updates PINEAPPLE",
			usage: dialog.Usage{InputTokens: 3473, OutputTokens: 610, ReasoningOutputTokens: 534},
		},
		{
			recording: "joined-answer", joined: 1, begins: "The sea has always stood", ends: "a source of life, perspective, and endless wonder.\n\nParis",
			usage: dialog.Usage{InputTokens: 6462, OutputTokens: 3360, ReasoningOutputTokens: 2880},
		},
		{
			recording: "joined-refused", begins: "The reconciler is the part of React", ends: "what UI changes need to be made.",
			usage: dialog.Usage{InputTokens: 3418, OutputTokens: 158, ReasoningOutputTokens: 79},
		},
	} {
		t.Run(c.recording, func(t *testing.T) {
			t.Parallel()
			e, r := replayed(t, c.recording)
			r.joining = make(chan dialog.Message)
			req := conversation
			req.Tools, req.Joining = r.tools, r.joining

			reply, err := e.Step(t.Context(), req)

			text := reply.Message.Text()
			if err != nil || reply.Joined != c.joined || reply.Usage != c.usage || !strings.HasPrefix(text, c.begins) || !strings.HasSuffix(text, c.ends) {
				t.Errorf("Step on the recording = %+v, %v; want a text from %q to %q, the usage %+v and %d joined", reply, err, c.begins, c.ends, c.usage, c.joined)
			}
		})
	}
}

// Pipeline: A prompt the runtime ends while the model writes fails without the model's words.
// Pipeline: A prompt without usage and without words is the bare error.
// Pipeline: A prompt without usage fails with the runtime's last words.
// Pipeline: The Antigravity runtime's failed request fails the call with its text.
func TestARecordedPromptWithoutUsageFailsWithWhatTheRuntimeReported(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		// recording ends with a prompt the runtime answered without usage, after answered prompts.
		recording, session string
		answered           int
		want               string
	}{
		{recording: "terminated", want: "the engine reported no usage."},
		{recording: "terminated-thinking", session: "0bdc392c-7c33-4b28-ba3c-477b08cbd452", want: "the engine reported no usage."},
		{
			recording: "failed", answered: 1,
			want: "the engine reported no usage. The Antigravity CLI said: ⚠ There was a network issue connecting to the server, please try again.",
		},
	} {
		t.Run(c.recording, func(t *testing.T) {
			t.Parallel()
			e, r := replayed(t, c.recording)
			req := conversation
			req.Session, req.Tools = c.session, r.tools
			for range c.answered {
				reply, err := e.Step(t.Context(), req)
				if err != nil {
					t.Fatalf("Step on the recording = %v; want nil", err)
				}
				req.Session = reply.Session
			}
			if reply, err := e.Step(t.Context(), req); !errors.Is(err, engine.ErrNoUsage) || err.Error() != c.want || reply.Usage != (dialog.Usage{UsageState: dialog.UsageUnavailable}) {
				t.Errorf("Step on the prompt the runtime ended without usage = %+v, %v; want unavailable usage and %q", reply.Usage, err, c.want)
			}
		})
	}
}

// Pipeline: The runtime's chunks become reports.
func TestTheRecordedChunksOfTheRuntimeBecomeReports(t *testing.T) {
	t.Parallel()
	e, r := replayed(t, "lost")
	var got []dialog.Message
	req := conversation
	req.Session, req.Tools = "d65dcf9f-fb00-4872-ad00-f3e7d6359d40", r.tools
	req.Watch = func(m dialog.Message) { got = append(got, m) }
	reply, err := e.Step(t.Context(), req)
	if err != nil || len(reply.Message.Parts) != 2 {
		t.Fatalf("Step(req) = %+v, %v; want the thought and the text of the recording, nil", reply, err)
	}
	want := []dialog.Message{{Role: dialog.Assistant, Parts: reply.Message.Parts[:1]}, reply.Message}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step reported the chunks as %v; want %v", got, want)
	}
}
