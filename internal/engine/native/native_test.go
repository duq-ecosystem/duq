package native

import (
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

// errNoRoute is the error of every request through unreachableTransport.
var errNoRoute = errors.New("no route to the model provider")

// unreachableTransport is an HTTP transport through which no request reaches a server.
type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errNoRoute
}

// unreachable returns the configuration of a provider no request reaches, so that a check of a key fails at once.
func unreachable() engine.Config {
	return engine.Config{URL: "https://provider.invalid", Timeout: time.Minute, Transport: unreachableTransport{}}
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

type staticCredentials string

func (c staticCredentials) Load(context.Context) (string, bool, error) {
	return string(c), true, nil
}
func (c staticCredentials) Save(context.Context, string) error { return nil }
func (c staticCredentials) Remove(context.Context) error       { return nil }

// streamTransport answers the requests in order with its streams, and records the body of each request.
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
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(s.streams[idx])),
	}, nil
}

// sent returns the request n of the transport as JSON values.
func (s *streamTransport) sent(t *testing.T, n int) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(s.requests[n], &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// messages returns the messages of the request n of the transport as JSON values.
func (s *streamTransport) messages(t *testing.T, n int) []any {
	t.Helper()
	msgs, ok := s.sent(t, n)["messages"].([]any)
	if !ok {
		t.Fatalf("the request %d holds no messages: %s", n, s.requests[n])
	}
	return msgs
}

// decoded returns the JSON values of text.
func decoded(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func newTestEngine(t *testing.T, tr http.RoundTripper) engine.Engine {
	t.Helper()
	eng, err := New(engine.Config{
		Model:       "test-model",
		URL:         "https://provider.invalid",
		Timeout:     time.Minute,
		Transport:   tr,
		Credentials: staticCredentials("sk-test"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return eng
}

// said is a message of the role with one text part.
func said(role dialog.Role, text string) dialog.Message {
	return dialog.Message{Role: role, Parts: []dialog.Part{{Type: dialog.Text, Content: text}}}
}

// stepOn runs a step that asks hi of a provider that answers with the stream.
func stepOn(t *testing.T, stream string, watch func(dialog.Message)) (engine.Reply, error) {
	t.Helper()
	return newTestEngine(t, &streamTransport{streams: []string{stream}}).Step(t.Context(), engine.Request{
		Messages: []dialog.Message{said(dialog.User, "hi")},
		Watch:    watch,
	})
}

func TestAnAnswerWithoutUsageFailsTheStep(t *testing.T) {
	t.Parallel()
	_, err := stepOn(t, "data: {\"choices\":[{\"delta\":{\"content\":\"pong\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", nil)
	if !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("Step returned %v, want %v", err, engine.ErrNoUsage)
	}
}

// Pipeline: The provider's reasoning is reported and returned.
func TestTheProvidersReasoningIsReportedAndReturned(t *testing.T) {
	t.Parallel()
	stream := ": keep-alive\n\n" +
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"reasoning_content\":\"Think\"},\"finish_reason\":null}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"Hi\",\"reasoning_content\":null},\"finish_reason\":null}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":\"stop\"}]}\n\n" +
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3}}\n\n" +
		"data: [DONE]\n\n"
	var got []dialog.Message
	reply, err := stepOn(t, stream, func(m dialog.Message) { got = append(got, m) })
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
	wantReply := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{think, hi}},
		Usage:   dialog.Usage{InputTokens: 7, OutputTokens: 3},
	}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Fatalf("the reply is %v, want %v", reply, wantReply)
	}
}

func TestAStreamThatEndsWithoutAFinishReasonFailsTheStep(t *testing.T) {
	t.Parallel()
	_, err := stepOn(t, "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":null}]}\n\n", nil)
	if !errors.Is(err, errStreamEnded) {
		t.Fatalf("Step returned %v, want %v", err, errStreamEnded)
	}
}

func TestAChunkTheAccumulatorRefusesFailsTheStep(t *testing.T) {
	t.Parallel()
	_, err := stepOn(t, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":1000000,\"id\":\"c0\",\"function\":{\"name\":\"read\"}}]}}]}\n\ndata: [DONE]\n\n", nil)
	if err == nil {
		t.Fatal("Step accepted a tool call at the index 1000000 of a message without one")
	}
}

// usageOf returns the usage of the reply to a stream with one answer that ends with the usage.
func usageOf(t *testing.T, usage string) dialog.Usage {
	t.Helper()
	reply, err := stepOn(t, "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":\"stop\"}]}\n\n"+
		"data: {\"choices\":[],\"usage\":"+usage+"}\n\n"+
		"data: [DONE]\n\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	return reply.Usage
}

// Pipeline: The cached tokens are counted.
func TestTheProvidersCachedTokensAreCounted(t *testing.T) {
	t.Parallel()
	got := usageOf(t, `{"prompt_tokens":1200,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":1000}}`)
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

func TestTheNativeRequestOfATurnBeginsWithTheRequestOfTheTurnBefore(t *testing.T) {
	t.Parallel()
	answer := "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n" +
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1}}\n\n" +
		"data: [DONE]\n\n"
	tr := &streamTransport{streams: []string{answer, answer}}
	eng := newTestEngine(t, tr)
	first := engine.Request{System: "system", Summary: "summary", Messages: []dialog.Message{
		said(dialog.User, "first"), said(dialog.Assistant, "one"), said(dialog.User, "second"),
	}}
	second := first
	second.Messages = append(slices.Clone(first.Messages), said(dialog.Assistant, "two"), said(dialog.User, "third"))
	for _, req := range []engine.Request{first, second} {
		if _, err := eng.Step(t.Context(), req); err != nil {
			t.Fatal(err)
		}
	}
	var before, after struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(tr.requests[0], &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(tr.requests[1], &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Messages) < len(before.Messages) {
		t.Fatalf("the second request has %d messages, fewer than the %d of the first", len(after.Messages), len(before.Messages))
	}
	last := len(before.Messages) - 1
	if !reflect.DeepEqual(before.Messages[:last], after.Messages[:last]) {
		t.Fatalf("the second request begins with %v, want %v", after.Messages[:last], before.Messages[:last])
	}
	was, is := before.Messages[last], after.Messages[last]
	if is.Role != was.Role || !strings.HasPrefix(is.Content, was.Content) {
		t.Fatalf("the message %d of the second request is %v, want one that begins with %v", last, is, was)
	}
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
	reply, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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
	wantCalls := []toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)}}
	if calls := mem.Calls(); !reflect.DeepEqual(calls, wantCalls) {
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
	wantTools := decoded(t, `[{"type":"function","function":{"name":"read_note","description":"Reads a note by path","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}}]`)
	if got := tr.sent(t, 0)["tools"]; !reflect.DeepEqual(got, wantTools) {
		t.Fatalf("the first request offers the tools %v, want %v", got, wantTools)
	}
	msgs := tr.messages(t, 1)
	want := decoded(t, `[
		{"role":"assistant","content":"","reasoning_content":"Let me read it.",
		 "tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_note","arguments":"{\"path\":\"a.md\"}"}}]},
		{"role":"tool","tool_call_id":"call_1","content":"hello note"}]`)
	if len(msgs) != 4 || !reflect.DeepEqual(msgs[2:], want) {
		t.Fatalf("the second request's messages are %v, want the system's, the user's, then %v", msgs, want)
	}
}

// failingTransport answers every request with its status and body, and counts the requests.
type failingTransport struct {
	status int
	body   string
	sent   *int
}

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	*f.sent++
	return &http.Response{StatusCode: f.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

// Pipeline: A failed request is sent once.
func TestAFailedRequestIsSentOnce(t *testing.T) {
	t.Parallel()
	sent := 0
	tr := failingTransport{status: http.StatusInternalServerError, body: `{"error":{"message":"Server busy"}}`, sent: &sent}
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{Messages: []dialog.Message{said(dialog.User, "hi")}})
	if want := "the model provider answered 500: Server busy"; err == nil || err.Error() != want {
		t.Fatalf("Step returned %v, want %q", err, want)
	}
	if sent != 1 {
		t.Fatalf("the provider was sent %d requests, want 1", sent)
	}
}

func TestAFailedResponseWhoseBodyCannotBeReadNamesItsStatus(t *testing.T) {
	t.Parallel()
	tr := failingTransport{status: http.StatusBadGateway, body: "<html>Bad Gateway</html>", sent: new(int)}
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{Messages: []dialog.Message{said(dialog.User, "hi")}})
	if want := "the model provider answered 502: Bad Gateway"; err == nil || err.Error() != want {
		t.Fatalf("Step returned %v, want %q", err, want)
	}
}

func TestANegativeToolCallIndexFailsTheStep(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{streams: []string{
		"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":-1,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"read\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n" +
			"data: [DONE]\n\n",
	}}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read"}, nil)
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{Messages: []dialog.Message{said(dialog.User, "go")}, Tools: mem})
	if err == nil {
		t.Fatal("Step accepted a tool call at the index -1")
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("tool calls = %+v, want none", calls)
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
	reply, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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
	msgs := tr.messages(t, 1)
	want := decoded(t, `{"role":"tool","content":"invalid arguments for tool \"read_note\": not JSON","tool_call_id":"call_1"}`)
	if len(msgs) != 4 || !reflect.DeepEqual(msgs[3], want) {
		t.Fatalf("the second request's messages are %v, want the last %v", msgs, want)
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
	tr := &streamTransport{streams: []string{
		"data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n" +
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1}}\n\n" +
			"data: [DONE]\n\n",
	}}
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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
	})
	if err != nil {
		t.Fatal(err)
	}
	want := decoded(t, `[
		{"role":"system","content":"sys"},
		{"role":"user","content":"hi\n\ncheck notes"},
		{"role":"assistant","content":"Checking.",
		 "tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_note","arguments":"{\"path\":\"a.md\"}"}}]},
		{"role":"tool","tool_call_id":"call_1","content":"alpha"},
		{"role":"assistant","content":"","reasoning_content":"next step",
		 "tool_calls":[{"id":"call_2","type":"function","function":{"name":"list_notes","arguments":"{}"}},
		               {"id":"call_3","type":"function","function":{"name":"read_note","arguments":"{\"path\":\"b.md\"}"}}]},
		{"role":"tool","tool_call_id":"call_2","content":"a.md,b.md"},
		{"role":"tool","tool_call_id":"call_3","content":"missing"},
		{"role":"assistant","content":"Done."},
		{"role":"assistant","content":"",
		 "tool_calls":[{"id":"call_4","type":"function","function":{"name":"ping","arguments":"{}"}}]},
		{"role":"assistant","content":"after"},
		{"role":"user","content":"thanks"}]`)
	if got := tr.sent(t, 0)["messages"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("the request's messages are\n%v\nwant\n%v", got, want)
	}
}

// Several calls in one round, and a second round.
func TestNativeEngineExecutesMultipleToolCallsInOrder(t *testing.T) {
	t.Parallel()
	tr := &streamTransport{
		streams: []string{
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"first\",\"arguments\":\"{\\\"n\\\":\"}},{\"index\":1,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"second\",\"arguments\":\"\"}}]}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"1}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c2\",\"type\":\"function\",\"function\":{\"name\":\"second\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":4}}\n\n" +
				"data: [DONE]\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"All set.\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":30,\"completion_tokens\":6}}\n\n" +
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
	reply, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{said(dialog.User, "go")},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	wantCalls := []toolstest.Call{
		{Name: "first", Arguments: json.RawMessage(`{"n":1}`)},
		{Name: "second", Arguments: json.RawMessage(`{}`)},
		{Name: "second", Arguments: json.RawMessage(`{}`)},
	}
	if got := mem.Calls(); !reflect.DeepEqual(got, wantCalls) {
		t.Fatalf("tool calls = %+v, want %+v", got, wantCalls)
	}
	want := dialog.Message{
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
	}
	if !reflect.DeepEqual(reply.Message, want) {
		t.Fatalf("reply = %+v, want %+v", reply.Message, want)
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
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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

func TestARequestWithoutToolsCarriesNoTools(t *testing.T) {
	t.Parallel()
	want := decoded(t, `{"model":"test-model","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"}],"stream":true,"stream_options":{"include_usage":true}}`)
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
			if _, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
				System:   "sys",
				Messages: []dialog.Message{said(dialog.User, "hello")},
				Tools:    tc.provider,
			}); err != nil {
				t.Fatalf("Step returned error %v", err)
			}
			if got := tr.sent(t, 0); !reflect.DeepEqual(any(got), want) {
				t.Fatalf("request body =\n%v\nwant\n%v", got, want)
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
			_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
				System:   "sys",
				Messages: []dialog.Message{said(dialog.User, "hello")},
				Tools:    tc.provider,
			})
			if !errors.Is(err, engine.ErrToolRejected) {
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
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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
	_, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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

	reply, err := newTestEngine(t, tr).Step(t.Context(), engine.Request{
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
		t.Fatalf("the step's tool part holds the arguments %s", got)
	}
}
