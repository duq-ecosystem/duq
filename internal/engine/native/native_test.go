package native

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	t.Parallel()
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"pong\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
	resp, err := readStream(strings.NewReader(stream), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resp.reply(dialog.Usage{}, nil); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("reply returned %v, want %v", err, engine.ErrNoUsage)
	}
}

func TestTheProvidersChunksBecomeReports(t *testing.T) {
	t.Parallel()
	stream := ": keep-alive\n\n" +
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"reasoning_content\":\"Think\"},\"finish_reason\":null}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":null}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"stop\"}]}\n\n" +
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3}}\n\n" +
		"data: [DONE]\n\n"
	var got []dialog.Message
	resp, err := readStream(strings.NewReader(stream), func(m dialog.Message) { got = append(got, m) })
	if err != nil {
		t.Fatal(err)
	}
	think := dialog.Part{Type: dialog.Reasoning, Content: "Think"}
	hi := dialog.Part{Type: dialog.Text, Content: "Hi"}
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{think}},
		{Role: dialog.Assistant, Parts: []dialog.Part{think, hi}},
		{Role: dialog.Assistant, Parts: []dialog.Part{think, hi}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the chunks were reported as %v, want %v", got, want)
	}
	reply, err := resp.reply(dialog.Usage{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantReply := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{think, hi}},
		Usage:   dialog.Usage{InputTokens: 7, OutputTokens: 3},
	}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Fatalf("the reply is %v, want %v", reply, wantReply)
	}
}

func TestAProvidersStreamThatEndsEarlyFailsTheCall(t *testing.T) {
	t.Parallel()
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":null}]}\n\n"
	_, err := readStream(strings.NewReader(stream), nil)
	if err == nil || err.Error() != "the model provider's stream ended early." {
		t.Fatalf("readStream returned %v, want the stream that ended early", err)
	}
}

// errNoRoute is the error of every request through unreachableTransport.
var errNoRoute = errors.New("no route to the model provider")

// unreachableTransport is an HTTP transport through which no request reaches a server.
type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errNoRoute
}

// unreachable returns the configuration of a provider no request reaches, so that a check of a key fails at once.
func unreachable() engine.Config {
	return engine.Config{URL: "http://provider.invalid", Timeout: time.Minute, Transport: unreachableTransport{}}
}

// answers is a sign-in dialogue in which the owner types the given answers in order. It records the errors of the
// checks it ran.
type answers struct {
	given   []string
	asked   []string
	checked []error
}

func (a *answers) Check(ctx context.Context, run func(context.Context) error) error {
	err := run(ctx)
	a.checked = append(a.checked, err)
	return err
}

func (a *answers) Ask(_ context.Context, question string) (string, error) {
	a.asked = append(a.asked, question)
	answer := a.given[0]
	a.given = a.given[1:]
	return answer, nil
}

func TestTheSignInAsksForTheKeyAndChecksIt(t *testing.T) {
	t.Parallel()
	d := &answers{given: []string{"sk-sent"}}
	err := Login(t.Context(), unreachable(), d, engine.Terminal{})
	if want := []string{"API key of the model provider"}; !slices.Equal(d.asked, want) {
		t.Fatalf("the sign-in asked %q, want %q", d.asked, want)
	}
	if !errors.Is(err, errNoRoute) {
		t.Fatalf("Login returned %v, want the failure of asking the unreachable provider about the key", err)
	}
	if len(d.checked) != 1 || !errors.Is(d.checked[0], errNoRoute) {
		t.Errorf("the dialogue's checks ended with %v, want the one check of the key", d.checked)
	}
}

// usageReply returns the reply of a stream with one answer that ends with the usage.
func usageReply(t *testing.T, usage string) engine.Reply {
	t.Helper()
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":\"stop\"}]}\n\n" +
		"data: {\"choices\":[],\"usage\":" + usage + "}\n\n" +
		"data: [DONE]\n\n"
	resp, err := readStream(strings.NewReader(stream), nil)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := resp.reply(dialog.Usage{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestTheProvidersCachedTokensBecomeTheCacheCount(t *testing.T) {
	t.Parallel()
	got := usageReply(t, `{"prompt_tokens":1200,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":1000}}`).Usage
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

func TestAUsageWithoutCachedTokensReportsNone(t *testing.T) {
	t.Parallel()
	got := usageReply(t, `{"prompt_tokens":7,"completion_tokens":3}`).Usage
	if want := (dialog.Usage{InputTokens: 7, OutputTokens: 3}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

// said is a message of the role with one text part.
func said(role dialog.Role, text string) dialog.Message {
	return dialog.Message{Role: role, Parts: []dialog.Part{{Type: dialog.Text, Content: text}}}
}

func TestTheNativeRequestOfATurnBeginsWithTheRequestOfTheTurnBefore(t *testing.T) {
	t.Parallel()
	first := engine.Request{System: "system", Summary: "summary", Messages: []dialog.Message{
		said(dialog.User, "first"), said(dialog.Assistant, "one"), said(dialog.User, "second"),
	}}
	second := first
	second.Messages = append(slices.Clone(first.Messages), said(dialog.Assistant, "two"), said(dialog.User, "third"))
	before, after := messages(first), messages(second)
	if len(after) < len(before) {
		t.Fatalf("the second request has %d messages, fewer than the %d of the first", len(after), len(before))
	}
	last := len(before) - 1
	if !reflect.DeepEqual(before[:last], after[:last]) {
		t.Fatalf("the second request begins with %v, want %v", after[:last], before[:last])
	}
	if after[last].Role != before[last].Role || !strings.HasPrefix(after[last].Content, before[last].Content) {
		t.Fatalf("the message %d of the second request is %v, want one that begins with %v", last, after[last], before[last])
	}
}

func TestTheAdapterHasNoRuntime(t *testing.T) {
	t.Parallel()
	if Adapter().Runtime {
		t.Error("the adapter states that it starts a runtime; it calls the model provider itself")
	}
}

type staticCredentials string

func (c staticCredentials) Load(context.Context) (string, bool, error) {
	return string(c), true, nil
}
func (c staticCredentials) Save(context.Context, string) error { return nil }
func (c staticCredentials) Remove(context.Context) error       { return nil }

type streamTransport struct {
	streams  []string
	requests [][]byte
}

func (s *streamTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	if err := req.Body.Close(); err != nil {
		return nil, err
	}
	s.requests = append(s.requests, body)
	idx := len(s.requests) - 1
	if idx >= len(s.streams) {
		return nil, errors.New("unexpected extra provider request")
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(s.streams[idx])),
	}, nil
}

func newTestEngine(tr http.RoundTripper) engine.Engine {
	eng, err := New(engine.Config{
		Model:       "test-model",
		URL:         "http://provider.invalid",
		Timeout:     time.Minute,
		Transport:   tr,
		Credentials: staticCredentials("sk-test"),
	})
	if err != nil {
		panic(err)
	}
	return eng
}

func TestNativeEngineExecutesToolCallsAndSumsUsage(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"Let me read it.\"}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"read_note\",\"arguments\":\"{\\\"path\\\":\"}}]}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"a.md\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":20,\"prompt_tokens_details\":{\"cached_tokens\":50}}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"Done.\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":140,\"completion_tokens\":10,\"prompt_tokens_details\":{\"cached_tokens\":100}}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:        "read_note",
		Description: "Reads a note by path",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
	}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "hello note"}, nil
	})
	eng := newTestEngine(tr)
	reply, err := eng.Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "open a.md")},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	if len(tr.requests) != 2 {
		t.Fatalf("got %d provider requests, want 2", len(tr.requests))
	}
	calls := mem.Calls()
	wantCalls := []toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)}}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("tool calls = %+v, want %+v", calls, wantCalls)
	}
	wantReply := engine.Reply{
		Message: dialog.Message{
			Role: dialog.Assistant,
			Parts: []dialog.Part{
				{Type: dialog.ToolCall, ID: "call_1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)},
				{Type: dialog.ToolResponse, ID: "call_1", Name: "read_note", Content: "hello note"},
				{Type: dialog.Text, Content: "Done."},
			},
		},
		Usage: dialog.Usage{InputTokens: 240, OutputTokens: 30, CacheReadInputTokens: 150},
	}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Fatalf("reply = %+v, want %+v", reply, wantReply)
	}

	var first, second map[string]any
	if err := json.Unmarshal(tr.requests[0], &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(tr.requests[1], &second); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(tr.requests[0], []byte(`"tools":[{"type":"function","function":{"name":"read_note","description":"Reads a note by path","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}}]`)) {
		t.Fatalf("first request missing expected tools definition: %s", tr.requests[0])
	}
	msgs, ok := second["messages"].([]any)
	if !ok || len(msgs) != 4 {
		t.Fatalf("second request messages = %#v, want 4 messages", second["messages"])
	}
	wantAssistant := map[string]any{
		"role":              "assistant",
		"content":           "",
		"reasoning_content": "Let me read it.",
		"tool_calls": []any{
			map[string]any{
				"id":   "call_1",
				"type": "function",
				"function": map[string]any{
					"name":      "read_note",
					"arguments": `{"path":"a.md"}`,
				},
			},
		},
	}
	if !reflect.DeepEqual(msgs[2], wantAssistant) {
		t.Fatalf("second request assistant message = %#v, want %#v", msgs[2], wantAssistant)
	}
	wantTool := map[string]any{
		"role":         "tool",
		"tool_call_id": "call_1",
		"content":      "hello note",
	}
	if !reflect.DeepEqual(msgs[3], wantTool) {
		t.Fatalf("second request tool message = %#v, want %#v", msgs[3], wantTool)
	}
}

// failingTransport answers every request with its status and body.
type failingTransport struct {
	status int
	body   string
}

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: f.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func TestAFailedResponseWhoseBodyCannotBeReadSaysSo(t *testing.T) {
	t.Parallel()
	_, err := newTestEngine(failingTransport{status: http.StatusBadGateway, body: "<html>Bad Gateway</html>"}).Step(t.Context(), engine.Request{
		Messages: []dialog.Message{said(dialog.User, "hi")},
	})
	want := "the model provider answered 502: Bad Gateway\ninvalid character '<' looking for beginning of value"
	if err == nil || err.Error() != want {
		t.Fatalf("Step returned %v, want %q", err, want)
	}
}

// Pipeline: A reply has its parts in the port's order.
func TestTheNativeReplyHoldsTheReasoningThenTheToolPartsThenTheText(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"ping\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"It answered.\"}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"content\":\"Done.\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":3}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "ping"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "pong"}, nil
	})
	reply, err := newTestEngine(tr).Step(t.Context(), engine.Request{
		Messages: []dialog.Message{said(dialog.User, "ping")},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	want := []dialog.Part{
		{Type: dialog.Reasoning, Content: "It answered."},
		{Type: dialog.ToolCall, ID: "call_1", Name: "ping", Arguments: json.RawMessage(`{}`)},
		{Type: dialog.ToolResponse, ID: "call_1", Name: "ping", Content: "pong"},
		{Type: dialog.Text, Content: "Done."},
	}
	if !reflect.DeepEqual(reply.Message.Parts, want) {
		t.Fatalf("parts = %+v, want %+v", reply.Message.Parts, want)
	}
}

func TestTheNativeEngineAnswersAMalformedToolCall(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"read_note\",\"arguments\":\"{\\\"path\\\":\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"Done.\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":3}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read_note"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "hello note"}, nil
	})
	reply, err := newTestEngine(tr).Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "open a.md")},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("tool calls = %+v, want none", calls)
	}
	if len(tr.requests) != 2 || !bytes.Contains(tr.requests[1], []byte(`{"role":"tool","content":"invalid arguments for tool \"read_note\": not JSON","tool_call_id":"call_1"}`)) {
		t.Fatalf("requests = %s, want a second one with the tool message of arguments that are not JSON", tr.requests)
	}
	if got := string(reply.Message.Parts[0].Arguments); got != `"{\"path\":"` {
		t.Fatalf("the reply holds the arguments %s", got)
	}
	if _, err := json.Marshal(reply.Message); err != nil {
		t.Fatalf("the reply is not marshalled: %v", err)
	}
}

func TestNativeEngineReplaysToolHistory(t *testing.T) {
	t.Parallel()
	req := engine.Request{
		System: "sys",
		Messages: []dialog.Message{
			said(dialog.User, "hi"),
			said(dialog.User, "check notes"),
			{
				Role: dialog.Assistant,
				Parts: []dialog.Part{
					{Type: dialog.Text, Content: "Checking."},
					{Type: dialog.ToolCall, ID: "call_1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)},
					{Type: dialog.ToolResponse, ID: "call_1", Name: "read_note", Content: "alpha"},
					{Type: dialog.Reasoning, Content: "next step"},
					{Type: dialog.ToolCall, ID: "call_2", Name: "list_notes"},
					{Type: dialog.ToolCall, ID: "call_3", Name: "read_note", Arguments: json.RawMessage(`{"path":"b.md"}`)},
					{Type: dialog.ToolResponse, ID: "call_2", Name: "list_notes", Content: "a.md,b.md"},
					{Type: dialog.ToolResponse, ID: "call_3", Name: "read_note", Content: "missing", IsError: true},
					{Type: dialog.Text, Content: "Done."},
				},
			},
			{
				Role: dialog.Assistant,
				Parts: []dialog.Part{
					{Type: dialog.ToolCall, ID: "call_4", Name: "ping"},
				},
			},
			said(dialog.Assistant, "after"),
			said(dialog.User, "thanks"),
		},
	}
	got := messages(req)
	want := []message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "hi\n\ncheck notes"},
		{
			Role:    "assistant",
			Content: "Checking.",
			ToolCalls: []toolCall{{
				ID:       "call_1",
				Type:     "function",
				Function: functionCall{Name: "read_note", Arguments: `{"path":"a.md"}`},
			}},
		},
		{Role: "tool", ToolCallID: "call_1", Content: "alpha"},
		{
			Role:             "assistant",
			ReasoningContent: "next step",
			ToolCalls: []toolCall{
				{ID: "call_2", Type: "function", Function: functionCall{Name: "list_notes", Arguments: "{}"}},
				{ID: "call_3", Type: "function", Function: functionCall{Name: "read_note", Arguments: `{"path":"b.md"}`}},
			},
		},
		{Role: "tool", ToolCallID: "call_2", Content: "a.md,b.md"},
		{Role: "tool", ToolCallID: "call_3", Content: "missing"},
		{Role: "assistant", Content: "Done."},
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID:       "call_4",
				Type:     "function",
				Function: functionCall{Name: "ping", Arguments: "{}"},
			}},
		},
		{Role: "assistant", Content: "after"},
		{Role: "user", Content: "thanks"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("messages(req) =\n%+v\nwant\n%+v", got, want)
	}
}

func TestNativeEngineExecutesMultipleToolCallsInOrder(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"first\",\"arguments\":\"{\\\"n\\\":\"}},{\"index\":1,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"second\",\"arguments\":\"\"}}]}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"1}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5,\"prompt_tokens_details\":{\"cached_tokens\":2}}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c2\",\"type\":\"function\",\"function\":{\"name\":\"second\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":4,\"prompt_tokens_details\":{\"cached_tokens\":8}}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"All set.\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":30,\"completion_tokens\":6,\"prompt_tokens_details\":{\"cached_tokens\":15}}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "first", Description: "First tool"}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "one"}, nil
	})
	mem.Add(tools.Tool{Name: "second", Description: "Second tool"}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "two", IsError: true}, nil
	})
	eng := newTestEngine(tr)
	reply, err := eng.Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "go")},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	if !bytes.Contains(tr.requests[0], []byte(`"parameters":{"type":"object"}`)) {
		t.Fatalf("first request missing empty object parameters schema: %s", tr.requests[0])
	}
	wantCalls := []toolstest.Call{
		{Name: "first", Arguments: json.RawMessage(`{"n":1}`)},
		{Name: "second", Arguments: json.RawMessage(`{}`)},
		{Name: "second", Arguments: json.RawMessage(`{}`)},
	}
	if got := mem.Calls(); !reflect.DeepEqual(got, wantCalls) {
		t.Fatalf("tool calls = %+v, want %+v", got, wantCalls)
	}
	wantReply := engine.Reply{
		Message: dialog.Message{
			Role: dialog.Assistant,
			Parts: []dialog.Part{
				{Type: dialog.ToolCall, ID: "c0", Name: "first", Arguments: json.RawMessage(`{"n":1}`)},
				{Type: dialog.ToolResponse, ID: "c0", Name: "first", Content: "one"},
				{Type: dialog.ToolCall, ID: "c1", Name: "second", Arguments: json.RawMessage(`{}`)},
				{Type: dialog.ToolResponse, ID: "c1", Name: "second", Content: "two", IsError: true},
				{Type: dialog.ToolCall, ID: "c2", Name: "second", Arguments: json.RawMessage(`{}`)},
				{Type: dialog.ToolResponse, ID: "c2", Name: "second", Content: "two", IsError: true},
				{Type: dialog.Text, Content: "All set."},
			},
		},
		Usage: dialog.Usage{InputTokens: 60, OutputTokens: 15, CacheReadInputTokens: 25},
	}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Fatalf("reply = %+v, want %+v", reply, wantReply)
	}
}

func TestNativeEngineReturnsToolCallError(t *testing.T) {
	t.Parallel()
	boom := errors.New("tool exploded")
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"fail\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "fail"}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{}, boom
	})
	_, err := newTestEngine(tr).Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "go")},
		Tools:    mem,
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Step returned %v, want %v", err, boom)
	}
	if len(tr.requests) != 1 {
		t.Fatalf("got %d provider requests, want 1", len(tr.requests))
	}
}

func TestTextOnlyRequestOmitsToolsAndMatchesLegacyJSON(t *testing.T) {
	t.Parallel()
	const want = `{"model":"test-model","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"}],"stream":true,"stream_options":{"include_usage":true}}`
	for _, tc := range []struct {
		name     string
		provider tools.Provider
	}{
		{name: "nil provider", provider: nil},
		{name: "empty provider", provider: toolstest.New()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr := &streamTransport{
				streams: []string{
					"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":\"stop\"}]}\n\n" +
						"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1}}\n\n" +
						"data: [DONE]\n\n",
				},
			}
			if _, err := newTestEngine(tr).Step(t.Context(), engine.Request{
				System:   "sys",
				Messages: []dialog.Message{said(dialog.User, "hello")},
				Tools:    tc.provider,
			}); err != nil {
				t.Fatalf("Step returned error %v", err)
			}
			if got := string(tr.requests[0]); got != want {
				t.Fatalf("request body =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestNativeEngineRejectsToolCallsWithoutOfferedTools(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		provider tools.Provider
	}{
		{name: "nil provider", provider: nil},
		{name: "empty provider", provider: toolstest.New()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr := &streamTransport{
				streams: []string{
					"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"x\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
						"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1}}\n\n" +
						"data: [DONE]\n\n",
				},
			}
			_, err := newTestEngine(tr).Step(t.Context(), engine.Request{
				System:   "sys",
				Messages: []dialog.Message{said(dialog.User, "hello")},
				Tools:    tc.provider,
			})
			if !errors.Is(err, engine.ErrToolRejected) || err.Error() != "the model tried to use a tool Duq did not offer." {
				t.Fatalf("Step returned %v, want %v", err, engine.ErrToolRejected)
			}
		})
	}
}

func TestNativeEngineReportsMissingUsageOnToolCallRound(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"read\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read"}, nil)
	_, err := newTestEngine(tr).Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "go")},
		Tools:    mem,
	})
	if !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("Step returned %v, want %v", err, engine.ErrNoUsage)
	}
	if len(mem.Calls()) != 0 {
		t.Fatalf("tool was called %d times, want 0", len(mem.Calls()))
	}
}

func TestNativeEngineRejectsEmptyToolCallsResponse(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read"}, nil)
	_, err := newTestEngine(tr).Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "go")},
		Tools:    mem,
	})
	if err == nil || !strings.Contains(err.Error(), "tool_calls") {
		t.Fatalf("Step returned %v, want empty tool_calls error", err)
	}
	if len(tr.requests) != 1 {
		t.Fatalf("got %d provider requests, want 1", len(tr.requests))
	}
}

func TestReadStreamRejectsNegativeToolCallIndex(t *testing.T) {
	t.Parallel()
	stream := "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":-1,\"id\":\"c0\",\"function\":{\"name\":\"read\"}}]}}]}\n\ndata: [DONE]\n\n"
	if _, err := readStream(strings.NewReader(stream), nil); err == nil {
		t.Fatal("readStream accepted negative tool call index, want error")
	}
}

func TestPipelineAStepsToolsAreCalledWithTheArgumentsJournaled(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"list_notes\",\"arguments\":\"\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"Done.\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":3}}\n\n" +
				"data: [DONE]\n\n",
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "list_notes"}, nil)

	reply, err := newTestEngine(tr).Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "list the notes")},
		Tools:    mem,
	})

	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	want := []toolstest.Call{{Name: "list_notes", Arguments: json.RawMessage(`{}`)}}
	if got := mem.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("tool calls = %+v, want %+v", got, want)
	}
	if got := string(reply.Message.Parts[0].Arguments); got != `{}` {
		t.Fatalf("the step's tool part holds the arguments %s, want {}", got)
	}
}
