package native_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/native"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// provider is a model provider of the test: it records the body of every request and answers the n-th with the
// status, 200 when it is zero, and the n-th body.
type provider struct {
	status   int
	bodies   []string
	requests [][]byte
}

func (p *provider) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, errors.Join(err, req.Body.Close())
	}
	if err := req.Body.Close(); err != nil {
		return nil, err
	}
	p.requests = append(p.requests, body)
	if len(p.requests) > len(p.bodies) {
		return nil, errors.New("unexpected extra provider request")
	}
	status := p.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(p.bodies[len(p.requests)-1]))}, nil
}

// config returns the configuration of the native engine on p with the key kept by credentials.
func config(p *provider, credentials adapter.Credentials) adapter.Config {
	return adapter.Config{
		Model:       "test-model",
		Timeout:     time.Minute,
		Provider:    adapter.Provider{URL: "http://provider.invalid", Transport: p},
		Credentials: credentials,
	}
}

// step runs one step of the native engine signed in on p.
func step(t *testing.T, p *provider, req engine.Request) (engine.Reply, error) {
	t.Helper()
	eng, err := native.New(config(p, enginetest.Kept("sk-test")))
	if err != nil {
		t.Fatal(err)
	}
	return eng.Step(t.Context(), req)
}

// stream returns the provider's stream of the chunks, ended by data: [DONE].
func stream(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\n\n")
	}
	return b.String() + "data: [DONE]\n\n"
}

// used is the last chunk of a call: its usage.
const used = `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":1}}`

// answered is a chunk of the text that ends the model's message with the reason.
func answered(text, reason string) string {
	return `{"choices":[{"delta":{"content":"` + text + `"},"finish_reason":"` + reason + `"}]}`
}

// asked returns a request of the user's text.
func asked(text string, provider tools.Provider) engine.Request {
	return engine.Request{System: "sys", Messages: []dialog.Message{dialog.TextMessage(dialog.User, text)}, Tools: provider}
}

// reading returns a provider of the one tool read.
func reading() *toolstest.Memory {
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read"}, nil)
	return mem
}

func TestAStepEndsWithTheErrorOfItsAnswer(t *testing.T) {
	t.Parallel()
	callRead := `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		tools  func() *toolstest.Memory
		is     error
		text   string
	}{
		{name: "401", status: http.StatusUnauthorized, is: engine.ErrSignedOut},
		{name: "402", status: http.StatusPaymentRequired, text: "the model provider's balance is used up."},
		{name: "a body that is not JSON", status: http.StatusBadGateway, body: "<html>Bad Gateway</html>",
			text: "the model provider answered 502: Bad Gateway\ninvalid character '<' looking for beginning of value"},
		{name: "length", body: stream(answered("Hi", "length"), used), is: engine.ErrCutOff},
		{name: "content_filter", body: stream(answered("", "content_filter"), used), is: engine.ErrRefused},
		{name: "an unknown reason", body: stream(answered("Hi", "eos"), used), text: "the model call ended early: eos."},
		{name: "no choice", body: stream(used), is: engine.ErrNoText},
		{name: "no usage", body: stream(answered("pong", "stop")), is: engine.ErrNoUsage},
		{name: "no usage of a round of tool calls", body: stream(callRead), tools: reading, is: engine.ErrNoUsage},
		{name: "a stream that ends early", body: "data: " + answered("Hi", "") + "\n\n", text: "the model provider's stream ended early."},
		{name: "a negative tool call index", body: stream(`{"choices":[{"delta":{"tool_calls":[{"index":-1,"id":"c0","function":{"name":"read"}}]}}]}`),
			text: "the model provider sent negative tool call index -1"},
		{name: "tool calls of no tool", body: stream(answered("", "tool_calls"), used), tools: reading,
			text: "the model call ended with tool_calls but named no tools."},
		{name: "a tool call when no provider is offered", body: stream(callRead, used), is: engine.ErrToolRejected},
		{name: "a tool call when no tool is offered", body: stream(callRead, used), tools: toolstest.New, is: engine.ErrToolRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := asked("hi", nil)
			var mem *toolstest.Memory
			if tc.tools != nil {
				mem = tc.tools()
				req.Tools = mem
			}
			_, err := step(t, &provider{status: tc.status, bodies: []string{tc.body}}, req)
			text := tc.text
			if tc.is != nil {
				text = tc.is.Error()
			}
			if err == nil || err.Error() != text || (tc.is != nil && !errors.Is(err, tc.is)) {
				t.Errorf("Step returned %v, want %q", err, text)
			}
			if mem != nil && len(mem.Calls()) != 0 {
				t.Errorf("the tools were called: %+v", mem.Calls())
			}
		})
	}
}

// Pipeline: A step without a kept key is signed out.
func TestAStepWithoutAKeptKeyIsSignedOut(t *testing.T) {
	t.Parallel()
	p := &provider{}
	eng, err := native.New(config(p, &enginetest.Credentials{}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Step(t.Context(), asked("hi", nil)); !errors.Is(err, engine.ErrSignedOut) {
		t.Errorf("Step returned %v, want %v", err, engine.ErrSignedOut)
	}
	if len(p.requests) != 0 {
		t.Errorf("the provider was asked %q, want nothing", p.requests)
	}
}

// Pipeline: The model's thinking reaches the watcher.
func TestTheModelsThinkingReachesTheWatcher(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{": keep-alive\n\n" + stream(
		`{"choices":[{"delta":{"role":"assistant","reasoning_content":"Think"},"finish_reason":null}]}`,
		answered("Hi", ""),
		answered("", "stop"),
		`{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3}}`,
	)}}
	var watched []dialog.Message
	req := asked("hi", nil)
	req.Watch = func(m dialog.Message) { watched = append(watched, m) }
	reply, err := step(t, p, req)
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
	if !reflect.DeepEqual(watched, want) {
		t.Errorf("the watcher received %v, want %v", watched, want)
	}
	// Pipeline: a usage without cached tokens reports none.
	wantReply := engine.Reply{Message: want[2], Usage: dialog.Usage{InputTokens: 7, OutputTokens: 3}}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Errorf("the reply is %v, want %v", reply, wantReply)
	}
}

// Pipeline: the provider's cached tokens become the cache count.
func TestTheProvidersCachedTokensBecomeTheCacheCount(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{stream(answered("Hi", "stop"),
		`{"choices":[],"usage":{"prompt_tokens":1200,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":1000}}}`)}}
	reply, err := step(t, p, asked("hi", nil))
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); err != nil || reply.Usage != want {
		t.Fatalf("Step returned the usage %+v, %v; want %+v", reply.Usage, err, want)
	}
}

// sentMessages returns the messages of the body of a request to the provider.
func sentMessages(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var sent struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatal(err)
	}
	return sent.Messages
}

// Pipeline: the native request of a turn begins with the request of the turn before.
func TestTheNativeRequestOfATurnBeginsWithTheRequestOfTheTurnBefore(t *testing.T) {
	t.Parallel()
	first := engine.Request{System: "system", Summary: "summary", Messages: []dialog.Message{
		dialog.TextMessage(dialog.User, "first"), dialog.TextMessage(dialog.Assistant, "one"), dialog.TextMessage(dialog.User, "second"),
	}}
	second := first
	second.Messages = append(slices.Clone(first.Messages), dialog.TextMessage(dialog.Assistant, "two"), dialog.TextMessage(dialog.User, "third"))
	p := &provider{bodies: []string{stream(answered("two", "stop"), used), stream(answered("three", "stop"), used)}}
	for _, req := range []engine.Request{first, second} {
		if _, err := step(t, p, req); err != nil {
			t.Fatal(err)
		}
	}
	before, after := sentMessages(t, p.requests[0]), sentMessages(t, p.requests[1])
	last := len(before) - 1
	if len(after) < len(before) || !reflect.DeepEqual(before[:last], after[:last]) {
		t.Fatalf("the second request sent %v, want it to begin with %v", after, before[:last])
	}
	if after[last]["role"] != before[last]["role"] || !strings.HasPrefix(fmt.Sprint(after[last]["content"]), fmt.Sprint(before[last]["content"])) {
		t.Fatalf("the message %d of the second request is %v, want one that begins with %v", last, after[last], before[last])
	}
}

func TestNativeEngineExecutesToolCallsAndSumsUsage(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{
		stream(
			`{"choices":[{"delta":{"reasoning_content":"Let me read it."}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_note","arguments":"{\"path\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a.md\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":20,"prompt_tokens_details":{"cached_tokens":50}}}`,
		),
		stream(answered("Done.", "stop"), `{"choices":[],"usage":{"prompt_tokens":140,"completion_tokens":10,"prompt_tokens_details":{"cached_tokens":100}}}`),
	}}
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:        "read_note",
		Description: "Reads a note by path",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
	}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "hello note"}, nil
	})
	reply, err := step(t, p, asked("open a.md", mem))
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	wantCalls := []toolstest.Call{{Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)}}
	if calls := mem.Calls(); !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("tool calls = %+v, want %+v", calls, wantCalls)
	}
	wantReply := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.ToolCall, ID: "call_1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)},
			{Type: dialog.ToolResponse, ID: "call_1", Name: "read_note", Content: "hello note"},
			{Type: dialog.Text, Content: "Done."},
		}},
		Usage: dialog.Usage{InputTokens: 240, OutputTokens: 30, CacheReadInputTokens: 150},
	}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Fatalf("reply = %+v, want %+v", reply, wantReply)
	}
	if !strings.Contains(string(p.requests[0]), `"tools":[{"type":"function","function":{"name":"read_note","description":"Reads a note by path","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}}]`) {
		t.Fatalf("first request missing expected tools definition: %s", p.requests[0])
	}
	msgs := sentMessages(t, p.requests[1])
	want := []map[string]any{
		{"role": "assistant", "content": "", "reasoning_content": "Let me read it.", "tool_calls": []any{map[string]any{
			"id": "call_1", "type": "function", "function": map[string]any{"name": "read_note", "arguments": `{"path":"a.md"}`},
		}}},
		{"role": "tool", "tool_call_id": "call_1", "content": "hello note"},
	}
	if len(msgs) != 4 || !reflect.DeepEqual(msgs[2:], want) {
		t.Fatalf("second request messages = %#v, want the user's and then %#v", msgs, want)
	}
}

func TestTheNativeEngineAnswersAMalformedToolCall(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{
		stream(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_note","arguments":"{\"path\":"}}]},"finish_reason":"tool_calls"}]}`, used),
		stream(answered("Done.", "stop"), used),
	}}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read_note"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "hello note"}, nil
	})
	reply, err := step(t, p, asked("open a.md", mem))
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("tool calls = %+v, want none", calls)
	}
	if len(p.requests) != 2 || !strings.Contains(string(p.requests[1]), `{"role":"tool","content":"invalid arguments for tool \"read_note\": not JSON","tool_call_id":"call_1"}`) {
		t.Fatalf("requests = %s, want a second one with the tool message of arguments that are not JSON", p.requests)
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
			dialog.TextMessage(dialog.User, "hi"),
			dialog.TextMessage(dialog.User, "check notes"),
			{Role: dialog.Assistant, Parts: []dialog.Part{
				{Type: dialog.Text, Content: "Checking."},
				{Type: dialog.ToolCall, ID: "call_1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)},
				{Type: dialog.ToolResponse, ID: "call_1", Name: "read_note", Content: "alpha"},
				{Type: dialog.Reasoning, Content: "next step"},
				{Type: dialog.ToolCall, ID: "call_2", Name: "list_notes"},
				{Type: dialog.ToolCall, ID: "call_3", Name: "read_note", Arguments: json.RawMessage(`{"path":"b.md"}`)},
				{Type: dialog.ToolResponse, ID: "call_2", Name: "list_notes", Content: "a.md,b.md"},
				{Type: dialog.ToolResponse, ID: "call_3", Name: "read_note", Content: "missing", IsError: true},
				{Type: dialog.Text, Content: "Done."},
			}},
			{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.ToolCall, ID: "call_4", Name: "ping"}}},
			dialog.TextMessage(dialog.Assistant, "after"),
			dialog.TextMessage(dialog.User, "thanks"),
		},
	}
	p := &provider{bodies: []string{stream(answered("ok", "stop"), used)}}
	if _, err := step(t, p, req); err != nil {
		t.Fatal(err)
	}
	var want []map[string]any
	if err := json.Unmarshal([]byte(`[
		{"role":"system","content":"sys"},
		{"role":"user","content":"hi\n\ncheck notes"},
		{"role":"assistant","content":"Checking.","tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_note","arguments":"{\"path\":\"a.md\"}"}}]},
		{"role":"tool","tool_call_id":"call_1","content":"alpha"},
		{"role":"assistant","content":"","reasoning_content":"next step","tool_calls":[
			{"id":"call_2","type":"function","function":{"name":"list_notes","arguments":"{}"}},
			{"id":"call_3","type":"function","function":{"name":"read_note","arguments":"{\"path\":\"b.md\"}"}}]},
		{"role":"tool","tool_call_id":"call_2","content":"a.md,b.md"},
		{"role":"tool","tool_call_id":"call_3","content":"missing"},
		{"role":"assistant","content":"Done."},
		{"role":"assistant","content":"","tool_calls":[{"id":"call_4","type":"function","function":{"name":"ping","arguments":"{}"}}]},
		{"role":"assistant","content":"after"},
		{"role":"user","content":"thanks"}
	]`), &want); err != nil {
		t.Fatal(err)
	}
	if got := sentMessages(t, p.requests[0]); !reflect.DeepEqual(got, want) {
		t.Fatalf("the request sent the messages\n%v\nwant\n%v", got, want)
	}
}

// Pipeline: A step's tools are called with the arguments journaled.
func TestNativeEngineExecutesMultipleToolCallsInOrder(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{
		stream(
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"first","arguments":"{\"n\":"}},{"index":1,"id":"c1","type":"function","function":{"name":"second","arguments":""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":2}}}`,
		),
		stream(
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c2","type":"function","function":{"name":"second","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":20,"completion_tokens":4,"prompt_tokens_details":{"cached_tokens":8}}}`,
		),
		stream(answered("All set.", "stop"), `{"choices":[],"usage":{"prompt_tokens":30,"completion_tokens":6,"prompt_tokens_details":{"cached_tokens":15}}}`),
	}}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "first", Description: "First tool"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "one"}, nil
	})
	mem.Add(tools.Tool{Name: "second", Description: "Second tool"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "two", IsError: true}, nil
	})
	reply, err := step(t, p, asked("go", mem))
	if err != nil {
		t.Fatalf("Step returned error %v", err)
	}
	if !strings.Contains(string(p.requests[0]), `"parameters":{"type":"object"}`) {
		t.Fatalf("first request missing empty object parameters schema: %s", p.requests[0])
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
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.ToolCall, ID: "c0", Name: "first", Arguments: json.RawMessage(`{"n":1}`)},
			{Type: dialog.ToolResponse, ID: "c0", Name: "first", Content: "one"},
			{Type: dialog.ToolCall, ID: "c1", Name: "second", Arguments: json.RawMessage(`{}`)},
			{Type: dialog.ToolResponse, ID: "c1", Name: "second", Content: "two", IsError: true},
			{Type: dialog.ToolCall, ID: "c2", Name: "second", Arguments: json.RawMessage(`{}`)},
			{Type: dialog.ToolResponse, ID: "c2", Name: "second", Content: "two", IsError: true},
			{Type: dialog.Text, Content: "All set."},
		}},
		Usage: dialog.Usage{InputTokens: 60, OutputTokens: 15, CacheReadInputTokens: 25},
	}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Fatalf("reply = %+v, want %+v", reply, wantReply)
	}
}

func TestNativeEngineReturnsToolCallError(t *testing.T) {
	t.Parallel()
	boom := errors.New("tool exploded")
	p := &provider{bodies: []string{
		stream(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"fail","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, used),
	}}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "fail"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{}, boom
	})
	if _, err := step(t, p, asked("go", mem)); !errors.Is(err, boom) {
		t.Fatalf("Step returned %v, want %v", err, boom)
	}
	if len(p.requests) != 1 {
		t.Fatalf("got %d provider requests, want 1", len(p.requests))
	}
}

func TestTextOnlyRequestOmitsToolsAndMatchesLegacyJSON(t *testing.T) {
	t.Parallel()
	const want = `{"model":"test-model","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"}],"stream":true,"stream_options":{"include_usage":true}}`
	for name, provided := range map[string]tools.Provider{"nil provider": nil, "empty provider": toolstest.New()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := &provider{bodies: []string{stream(answered("hi", "stop"), used)}}
			if _, err := step(t, p, asked("hello", provided)); err != nil {
				t.Fatalf("Step returned error %v", err)
			}
			if got := string(p.requests[0]); got != want {
				t.Fatalf("request body =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestTheSignInKeepsAKeyTheProviderAccepts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		status  int
		err     string
		refusal bool
		kept    bool
	}{
		{name: "accepted", status: http.StatusOK, kept: true},
		{name: "refused", status: http.StatusUnauthorized, err: "the provider refused this key", refusal: true},
		{name: "failed", status: http.StatusInternalServerError, err: "the model provider answered 500: no"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			kept := &enginetest.Credentials{}
			d := &enginetest.Dialogue{Answers: []string{"sk-sent"}}
			p := &provider{status: tc.status, bodies: []string{`{"error":{"message":"no"}}`}}
			err := native.Login(t.Context(), config(p, kept), d, adapter.Terminal{})
			if want := []string{"API key of the model provider"}; !slices.Equal(d.Asked, want) {
				t.Errorf("the sign-in asked %q, want %q", d.Asked, want)
			}
			if (err == nil) != (tc.err == "") || (err != nil && err.Error() != tc.err) {
				t.Errorf("Login returned %v, want %q", err, tc.err)
			}
			if refusal := (adapter.RefusalError{}); errors.As(err, &refusal) != tc.refusal {
				t.Errorf("Login returned %#v, a refusal: %v", err, tc.refusal)
			}
			if key, ok, err := kept.Load(t.Context()); err != nil || ok != tc.kept || (ok && key != "sk-sent") {
				t.Errorf("the sign-in kept %q, %v, %v; want kept: %v", key, ok, err, tc.kept)
			}
			if len(d.Checked) != 1 || !errors.Is(d.Checked[0], err) {
				t.Errorf("the dialogue's checks ended with %v, want the one check of the key", d.Checked)
			}
		})
	}
}

// silent is a provider that never answers: a request waits until its context ends.
type silent struct{}

func (silent) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

// onSilent returns the configuration of the native engine with a time limit of one second on a provider that never
// answers.
func onSilent(credentials adapter.Credentials) adapter.Config {
	return adapter.Config{Timeout: time.Second, Provider: adapter.Provider{URL: "http://provider.invalid", Transport: silent{}}, Credentials: credentials}
}

// Pipeline: A step that outlasts its time limit is the timeout.
func TestAStepThatOutlastsItsTimeLimitIsTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		eng, err := native.New(onSilent(enginetest.Kept("sk-test")))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := eng.Step(t.Context(), asked("hi", nil)); !errors.Is(err, engine.ErrTimeout) {
			t.Fatalf("Step returned %v, want %v", err, engine.ErrTimeout)
		}
	})
}

// Pipeline: A check that outlasts the engine's time limit fails as the timeout.
func TestACheckOfAKeyThatOutlastsTheTimeLimitIsTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		kept := &enginetest.Credentials{}
		d := &enginetest.Dialogue{Answers: []string{"sk-sent"}}
		if err := native.Login(t.Context(), onSilent(kept), d, adapter.Terminal{}); !errors.Is(err, engine.ErrTimeout) {
			t.Fatalf("Login returned %v, want %v", err, engine.ErrTimeout)
		}
		if _, ok, err := kept.Load(t.Context()); ok || err != nil {
			t.Fatalf("the sign-in kept a key: %v, %v", ok, err)
		}
	})
}

func TestSignedInIsWhetherTheProviderAcceptsTheKeptKey(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		status   int
		kept     *enginetest.Credentials
		signedIn bool
		asked    int
	}{
		{name: "accepted", status: http.StatusOK, kept: enginetest.Kept("sk-test"), signedIn: true, asked: 1},
		{name: "refused", status: http.StatusUnauthorized, kept: enginetest.Kept("sk-test"), asked: 1},
		{name: "no key", kept: &enginetest.Credentials{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &provider{status: tc.status, bodies: []string{"{}"}}
			signedIn, err := native.SignedIn(t.Context(), config(p, tc.kept))
			if err != nil || signedIn != tc.signedIn || len(p.requests) != tc.asked {
				t.Errorf("SignedIn returned %v, %v after %d requests; want %v after %d", signedIn, err, len(p.requests), tc.signedIn, tc.asked)
			}
		})
	}
}
