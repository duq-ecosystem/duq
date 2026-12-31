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
// status, 200 when it is zero, and the n-th body. With a script, it answers a request with the body of the script's
// model call that follows the model calls the request holds, once the request ends with the messages that call reads.
type provider struct {
	status   int
	statuses []int
	script   *enginetest.Script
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
	n := len(p.requests) - 1
	if p.script != nil {
		n = strings.Count(string(body), `"role":"assistant"`)
		read := strings.Join(p.script.Calls[n].Joined, "\\n\\n")
		if read != "" && !strings.Contains(string(body), `{"role":"user","content":"`+read+`"}]`) {
			return nil, fmt.Errorf("the request of the model call %d is %s; want it to end with %q", n, body, read)
		}
	}
	if n >= len(p.bodies) {
		return nil, errors.New("unexpected extra provider request")
	}
	status := p.status
	if n < len(p.statuses) && p.statuses[n] != 0 {
		status = p.statuses[n]
	}
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(p.bodies[n]))}, nil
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
	eng := native.New(config(p, enginetest.Kept("sk-test")))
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

// scripted returns the provider whose n-th stream is the n-th model call of the script: its reasoning, its text, its
// tool calls, the finish reason and, unless the script has none, its usage.
func scripted(t *testing.T, script enginetest.Script) *provider {
	t.Helper()
	p := &provider{script: &script}
	for i, call := range script.Calls {
		var chunks []any
		delta := func(d map[string]any) {
			chunks = append(chunks, map[string]any{"choices": []any{map[string]any{"delta": d}}})
		}
		delta(map[string]any{"reasoning_content": call.Reasoning})
		delta(map[string]any{"content": call.Text})
		reason := "stop"
		for j, tc := range call.Tools {
			reason = "tool_calls"
			delta(map[string]any{"tool_calls": []any{map[string]any{
				"index": j, "id": fmt.Sprintf("call_%d_%d", i, j), "type": "function",
				"function": map[string]any{"name": tc.Name, "arguments": string(tc.Arguments)},
			}}})
		}
		chunks = append(chunks, map[string]any{"choices": []any{map[string]any{"delta": map[string]any{}, "finish_reason": reason}}})
		if !script.NoUsage {
			u := call.Usage
			chunks = append(chunks, map[string]any{"choices": []any{}, "usage": map[string]any{
				"prompt_tokens": u.InputTokens, "completion_tokens": u.OutputTokens,
				"cache_creation_input_tokens": u.CacheCreationInputTokens,
				"prompt_tokens_details":       map[string]any{"cached_tokens": u.CacheReadInputTokens},
				"completion_tokens_details":   map[string]any{"reasoning_tokens": u.ReasoningOutputTokens},
			}})
		}
		lines := make([]string, len(chunks))
		for k, c := range chunks {
			b, err := json.Marshal(c)
			if err != nil {
				t.Fatalf("json.Marshal(%v) = %v; want nil", c, err)
			}
			lines[k] = string(b)
		}
		p.bodies = append(p.bodies, stream(lines...))
	}
	return p
}

// Pipeline: Every implementation of the engine port passes the one suite.
func TestTheNativeEngineKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(t *testing.T, script enginetest.Script) engine.Engine {
		t.Helper()
		eng := native.New(config(scripted(t, script), enginetest.Kept("sk-test")))
		return eng
	})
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
		{name: "Pipeline_A_providers_error_without_a_message_is_told_by_its_status", status: http.StatusBadGateway,
			body: "<html>Bad Gateway</html>", text: "the model provider answered 502: Bad Gateway"},
		// Pipeline: Engine reports an answer that was cut off.
		{name: "length", body: stream(answered("Hi", "length"), used), is: engine.ErrCutOff},
		// Pipeline: Engine reports a refusal.
		{name: "content_filter", body: stream(answered("", "content_filter"), used), is: engine.ErrRefused},
		{name: "unknown_reason", body: stream(answered("Hi", "eos"), used), text: "the model call ended early: eos."},
		// Pipeline: A native stream without a finish reason ended early.
		{name: "no_finish_reason", body: stream(used), text: "the model provider's stream ended early."},
		// Pipeline: Engine reports an answer without usage.
		{name: "no_usage_of_a_tool_round", body: stream(callRead), tools: reading, is: engine.ErrNoUsage},
		// Pipeline: A stream that ends before it is done fails the step.
		// Pipeline: A provider's stream that ends early fails the call.
		{name: "stream_ends_early", body: "data: " + answered("Hi", "") + "\n\n", text: "the model provider's stream ended early."},
		// Pipeline: A negative tool call index fails the step.
		{name: "negative_tool_call_index", body: stream(`{"choices":[{"delta":{"tool_calls":[{"index":-1,"id":"c0","function":{"name":"read"}}]}}]}`),
			text: "the model provider sent tool call index -1 after 0 calls"},
		// Pipeline: A tool call index past the next free one fails the step.
		{name: "tool_call_index_past_the_next", body: stream(`{"choices":[{"delta":{"tool_calls":[{"index":2,"id":"c0","function":{"name":"read"}}]}}]}`),
			text: "the model provider sent tool call index 2 after 0 calls"},
		{name: "tool_calls_of_no_tool", body: stream(answered("", "tool_calls"), used), tools: reading,
			text: "the model call ended with tool_calls but named no tools."},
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
			switch {
			case tc.is != nil && !errors.Is(err, tc.is):
				t.Errorf("Step(req) = %v; want %v", err, tc.is)
			case tc.is == nil && (err == nil || err.Error() != tc.text):
				t.Errorf("Step(req) = %v; want the error %q", err, tc.text)
			}
			if mem != nil && len(mem.Calls()) != 0 {
				t.Errorf("Step(req) called the tools %+v; want no call", mem.Calls())
			}
		})
	}
}

// Pipeline: A step without a kept key is signed out.
func TestAStepWithoutAKeptKeyIsSignedOut(t *testing.T) {
	t.Parallel()
	p := &provider{}
	eng := native.New(config(p, &enginetest.Credentials{}))
	if _, err := eng.Step(t.Context(), asked("hi", nil)); !errors.Is(err, engine.ErrSignedOut) {
		t.Errorf("Step(hi) = %v; want %v", err, engine.ErrSignedOut)
	}
	if len(p.requests) != 0 {
		t.Errorf("Step(hi) asked the provider %q; want nothing", p.requests)
	}
}

// Pipeline: The model's thinking reaches the watcher.
// Pipeline: The provider's chunks become reports.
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
		t.Fatalf("Step(hi) = %v; want nil", err)
	}
	think := dialog.Part{Type: dialog.Reasoning, Content: "Think"}
	hi := dialog.Part{Type: dialog.Text, Content: "Hi"}
	want := []dialog.Message{
		{Role: dialog.Assistant, Parts: []dialog.Part{think}},
		{Role: dialog.Assistant, Parts: []dialog.Part{think, hi}},
	}
	if !reflect.DeepEqual(watched, want) {
		t.Errorf("Step(hi) reported to the watcher %v; want %v", watched, want)
	}
	// Pipeline: a usage without cached tokens reports none.
	wantReply := engine.Reply{Message: want[1], Usage: dialog.Usage{InputTokens: 7, OutputTokens: 3}}
	if !reflect.DeepEqual(reply, wantReply) {
		t.Errorf("Step(hi) = %v; want %v", reply, wantReply)
	}
}

func TestNativeEngineStreamsReasoningDeltaFieldAndSendsConfiguredReasoningEffort(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{
		stream(
			`{"choices":[{"delta":{"role":"assistant","reasoning":"Plan first."},"finish_reason":null}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c_r1","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
			used,
		),
		stream(
			`{"choices":[{"delta":{"reasoning":"Synthesize."},"finish_reason":null}]}`,
			answered("Ready.", "stop"),
			used,
		),
	}}
	cfg := config(p, enginetest.Kept("sk-test"))
	cfg.ReasoningEffort = "high"
	eng := native.New(cfg)

	var watched []dialog.Message
	req := asked("audit", reading())
	req.Watch = func(m dialog.Message) { watched = append(watched, m) }
	rep, err := eng.Step(t.Context(), req)
	if err != nil {
		t.Fatalf("Step(audit) = %v; want nil", err)
	}
	if !strings.Contains(string(p.requests[0]), `"reasoning_effort":"high"`) {
		t.Fatalf("first request missing reasoning_effort=high: %s", p.requests[0])
	}
	if !strings.Contains(string(p.requests[1]), `"reasoning_content":"Plan first."`) {
		t.Fatalf("second request did not replay reasoning delta as reasoning_content: %s", p.requests[1])
	}
	if len(watched) == 0 || watched[0].Parts[0].Type != dialog.Reasoning || watched[0].Parts[0].Content != "Plan first." {
		t.Fatalf("watched[0] = %+v; want Plan first. reasoning", watched)
	}
	if rep.Message.Parts[0].Type != dialog.Reasoning || !strings.Contains(rep.Message.Parts[0].Content, "Synthesize.") {
		t.Fatalf("final reply reasoning = %+v; want Synthesize.", rep.Message.Parts)
	}
}

// Pipeline: the provider's cached tokens become the cache count.
func TestTheProvidersCachedTokensBecomeTheCacheCount(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{stream(answered("Hi", "stop"),
		`{"choices":[],"usage":{"prompt_tokens":1200,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":1000}}}`)}}
	reply, err := step(t, p, asked("hi", nil))
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); err != nil || reply.Usage != want {
		t.Errorf("Step(hi) = the usage %+v, %v; want %+v, nil", reply.Usage, err, want)
	}
}

// sentMessages returns the messages of the body of a request to the provider.
func sentMessages(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var sent struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatalf("unmarshalling the request body %s: %v", body, err)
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
			t.Fatalf("Step(req) = %v; want nil", err)
		}
	}
	before, after := sentMessages(t, p.requests[0]), sentMessages(t, p.requests[1])
	last := len(before) - 1
	if len(after) < len(before) || !reflect.DeepEqual(before[:last], after[:last]) {
		t.Fatalf("Step(second) sent the messages %v; want them to begin with %v", after, before[:last])
	}
	if after[last]["role"] != before[last]["role"] || !strings.HasPrefix(fmt.Sprint(after[last]["content"]), fmt.Sprint(before[last]["content"])) {
		t.Errorf("Step(second) sent the message %d %v; want one that begins with %v", last, after[last], before[last])
	}
}

// The native engine sends the definitions of the tools and the exchange of a tool call, split over chunks.
// Pipeline: A tool call is followed by its response.
func TestTheNativeEngineSendsTheExchangeOfAToolCall(t *testing.T) {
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
	_, err := step(t, p, asked("open a.md", mem))
	if err != nil {
		t.Fatalf("Step(open a.md) = %v; want nil", err)
	}
	if len(p.requests) != 2 {
		t.Fatalf("Step(open a.md) asked the provider %d times; want 2", len(p.requests))
	}
	if !strings.Contains(string(p.requests[0]), `"tools":[{"type":"function","function":{"name":"read_note","description":"Reads a note by path","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}}]`) {
		t.Errorf("Step(open a.md) sent first %s; want the definition of read_note in its tools", p.requests[0])
	}
	msgs := sentMessages(t, p.requests[1])
	want := []map[string]any{
		{"role": "assistant", "content": "", "reasoning_content": "Let me read it.", "tool_calls": []any{map[string]any{
			"id": "call_1", "type": "function", "function": map[string]any{"name": "read_note", "arguments": `{"path":"a.md"}`},
		}}},
		{"role": "tool", "tool_call_id": "call_1", "content": "hello note"},
	}
	if len(msgs) != 4 || !reflect.DeepEqual(msgs[2:], want) {
		t.Errorf("Step(open a.md) sent second the messages %#v; want the system's, the user's and then %#v", msgs, want)
	}
}

// Pipeline: Arguments that are not JSON are answered as an error.
// Pipeline: The native engine answers a malformed tool call.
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
		t.Fatalf("Step(open a.md) = %v; want nil", err)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Step(open a.md) called the tools %+v; want no call", calls)
	}
	if len(p.requests) != 2 || !strings.Contains(string(p.requests[1]), `{"role":"tool","content":"[tool error]\ninvalid arguments for tool \"read_note\": not JSON","tool_call_id":"call_1"}`) {
		t.Errorf("Step(open a.md) sent %s; want a second request with the tool message of arguments that are not JSON", p.requests)
	}
	if parts := reply.Message.Parts; len(parts) == 0 || string(parts[0].Arguments) != `"{\"path\":"` {
		t.Errorf("Step(open a.md) = the parts %+v; want first the call with the arguments %s", parts, `"{\"path\":"`)
	}
	if _, err := json.Marshal(reply.Message); err != nil {
		t.Errorf("json.Marshal(reply.Message) = %v; want nil", err)
	}
}

// Pipeline: A tool's error is marked the same way in the replayed history.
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
		t.Fatalf("Step(req) = %v; want nil", err)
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
		{"role":"tool","tool_call_id":"call_3","content":"[tool error]\nmissing"},
		{"role":"assistant","content":"Done."},
		{"role":"assistant","content":"","tool_calls":[{"id":"call_4","type":"function","function":{"name":"ping","arguments":"{}"}}]},
		{"role":"assistant","content":"after"},
		{"role":"user","content":"thanks"}
	]`), &want); err != nil {
		t.Fatalf("unmarshalling the wanted messages: %v", err)
	}
	if got := sentMessages(t, p.requests[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("Step(req) sent the messages\n%v\nwant\n%v", got, want)
	}
}

// Pipeline: A step's tools are called with the arguments journaled.
// Pipeline: The pieces of two tool calls that interleave make two calls.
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
		t.Fatalf("Step(go) = %v; want nil", err)
	}
	if !strings.Contains(string(p.requests[0]), `"parameters":{"type":"object"}`) {
		t.Errorf("Step(go) sent first %s; want the parameters {\"type\":\"object\"}", p.requests[0])
	}
	gotCalls := mem.Calls()
	firstCall := toolstest.Call{Name: "first", Arguments: json.RawMessage(`{"n":1}`)}
	secondCall := toolstest.Call{Name: "second", Arguments: json.RawMessage(`{}`)}
	if len(gotCalls) != 3 || !reflect.DeepEqual(gotCalls[2], secondCall) ||
		(!reflect.DeepEqual(gotCalls[:2], []toolstest.Call{firstCall, secondCall}) &&
			!reflect.DeepEqual(gotCalls[:2], []toolstest.Call{secondCall, firstCall})) {
		t.Errorf("Step(go) called the tools %+v; want first and second in round 1 then second in round 2", gotCalls)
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
		t.Errorf("Step(go) = %+v; want %+v", reply, wantReply)
	}
}

// Pipeline: A tool's error is marked in the call that follows the tool.
func TestTheNativeEngineTellsTheModelThatAToolFailed(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{
		stream(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"read_note","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, used),
		stream(answered("It is missing.", "stop"), used),
	}}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "read_note"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "no such note", IsError: true}, nil
	})
	if _, err := step(t, p, asked("open a.md", mem)); err != nil {
		t.Fatalf("Step(open a.md) = %v; want nil", err)
	}
	if len(p.requests) != 2 {
		t.Fatalf("Step(open a.md) asked the provider %d times; want 2", len(p.requests))
	}
	msgs := sentMessages(t, p.requests[1])
	want := map[string]any{"role": "tool", "tool_call_id": "c0", "content": "[tool error]\nno such note"}
	if got := msgs[len(msgs)-1]; !reflect.DeepEqual(got, want) {
		t.Errorf("Step(open a.md) sent second the tool message %v; want %v", got, want)
	}
}

// Pipeline: The native engine tells the model the tool is unknown.
func TestTheNativeEngineTellsTheModelTheToolIsUnknown(t *testing.T) {
	t.Parallel()
	p := &provider{bodies: []string{
		stream(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"delete_note","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, used),
		stream(answered("I cannot.", "stop"), used),
	}}
	reply, err := step(t, p, asked("delete it", nil))
	if want := dialog.TextMessage(dialog.Assistant, "I cannot."); err != nil || !reflect.DeepEqual(reply.Message, want) {
		t.Errorf("Step(delete it) = %+v, %v; want %+v, nil", reply.Message, err, want)
	}
	if len(p.requests) != 2 || !strings.Contains(string(p.requests[1]), `{"role":"tool","content":"[tool error]\nunknown tool \"delete_note\"","tool_call_id":"c0"}`) {
		t.Errorf("Step(delete it) sent %s; want a second request with the tool message of the unknown tool", p.requests)
	}
}

// Pipeline: A native answer of stop without text is a reply.
func TestANativeAnswerOfStopWithoutTextIsAReply(t *testing.T) {
	t.Parallel()
	reply, err := step(t, &provider{bodies: []string{stream(answered("", "stop"), used)}}, asked("hi", nil))
	want := engine.Reply{Message: dialog.Message{Role: dialog.Assistant}, Usage: dialog.Usage{InputTokens: 3, OutputTokens: 1}}
	if err != nil || !reflect.DeepEqual(reply, want) {
		t.Errorf("Step(hi) = %+v, %v; want %+v, nil", reply, err, want)
	}
}

func TestTextOnlyRequestOmitsToolsAndMatchesLegacyJSON(t *testing.T) {
	t.Parallel()
	const want = `{"model":"test-model","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"}],"stream":true,"stream_options":{"include_usage":true}}`
	for name, provided := range map[string]tools.Provider{"nil_provider": nil, "empty_provider": toolstest.New()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := &provider{bodies: []string{stream(answered("hi", "stop"), used)}}
			if _, err := step(t, p, asked("hello", provided)); err != nil {
				t.Fatalf("Step(hello) = %v; want nil", err)
			}
			if got := string(p.requests[0]); got != want {
				t.Errorf("Step(hello) sent the body\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// Pipeline: A key the provider refuses is a refusal and an unreachable provider is not.
// Pipeline: The native key is checked inside the dialogue's check.
func TestTheSignInKeepsAKeyTheProviderAccepts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		status  int
		down    error
		err     string
		refused []string
		kept    bool
	}{
		{name: "accepted", status: http.StatusOK, kept: true},
		{name: "refused", status: http.StatusUnauthorized, err: enginetest.ErrNoAnswer.Error(), refused: []string{"the provider refused this key"}},
		// Pipeline: A failed check keeps nothing.
		// Pipeline: A failure that is not a refusal ends the sign-in.
		{name: "failed", status: http.StatusInternalServerError, err: "the model provider answered 500: no"},
		{name: "unreachable", down: errProviderDown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			kept := &enginetest.Credentials{}
			d := &enginetest.Dialogue{Answers: []string{"sk-sent"}}
			p := &provider{status: tc.status, bodies: []string{`{"error":{"message":"no"}}`}}
			cfg := config(p, kept)
			if tc.down != nil {
				cfg.Provider.Transport = down{tc.down}
			}
			err := native.Login(t.Context(), cfg, d)
			if want := []string{"API key of the model provider"}; !slices.Equal(d.Asked, want) {
				t.Errorf("Login asked %q; want %q", d.Asked, want)
			}
			if tc.down != nil && !errors.Is(err, tc.down) {
				t.Errorf("Login(ctx, cfg, d) = %v; want the transport's error %v", err, tc.down)
			}
			if tc.down == nil && ((err == nil) != (tc.err == "") || (err != nil && err.Error() != tc.err)) {
				t.Errorf("Login(ctx, cfg, d) = %v; want %q", err, tc.err)
			}
			if !slices.Equal(d.Refused, tc.refused) {
				t.Errorf("Login showed the refusals %q; want %q", d.Refused, tc.refused)
			}
			if key, ok, err := kept.Load(t.Context()); err != nil || ok != tc.kept || (ok && key != "sk-sent") {
				t.Errorf("after Login, Load() = %q, %v, %v; want kept %v", key, ok, err, tc.kept)
			}
		})
	}
}

// errProviderDown is the error of a transport that does not reach the provider.
var errProviderDown = errors.New("the provider is not reachable")

// down is a transport that fails every request with its error.
type down struct{ err error }

func (d down) RoundTrip(*http.Request) (*http.Response, error) { return nil, d.err }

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

// Pipeline: Engine ends a call at the time limit.
// Pipeline: A step that outlasts its time limit is the timeout.
func TestAStepThatOutlastsItsTimeLimitIsTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		eng := native.New(onSilent(enginetest.Kept("sk-test")))
		if _, err := eng.Step(t.Context(), asked("hi", nil)); !errors.Is(err, engine.ErrTimeout) {
			t.Errorf("Step(hi) = %v; want %v", err, engine.ErrTimeout)
		}
	})
}

// Pipeline: A check that outlasts the engine's time limit fails as the timeout.
func TestACheckOfAKeyThatOutlastsTheTimeLimitIsTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		kept := &enginetest.Credentials{}
		d := &enginetest.Dialogue{Answers: []string{"sk-sent"}}
		if err := native.Login(t.Context(), onSilent(kept), d); !errors.Is(err, engine.ErrTimeout) {
			t.Errorf("Login(ctx, cfg, d) = %v; want %v", err, engine.ErrTimeout)
		}
		if _, ok, err := kept.Load(t.Context()); ok || err != nil {
			t.Errorf("after Login, Load() = kept %v, %v; want false, nil", ok, err)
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
		{name: "no_key", kept: &enginetest.Credentials{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &provider{status: tc.status, bodies: []string{"{}"}}
			signedIn, err := native.SignedIn(t.Context(), config(p, tc.kept))
			if err != nil || signedIn != tc.signedIn || len(p.requests) != tc.asked {
				t.Errorf("SignedIn(ctx, cfg) = %v, %v after %d requests; want %v, nil after %d", signedIn, err, len(p.requests), tc.signedIn, tc.asked)
			}
		})
	}
}

// keyed is a provider that refuses every key but accepted.
type keyed struct{ accepted string }

func (k keyed) RoundTrip(req *http.Request) (*http.Response, error) {
	status, body := http.StatusUnauthorized, `{"error":{"message":"invalid key"}}`
	if req.Header.Get("Authorization") == "Bearer "+k.accepted {
		status, body = http.StatusOK, `{"data":[]}`
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

// savedKeys keeps a secret in memory and records every secret saved.
type savedKeys struct {
	enginetest.Credentials
	saved []string
}

func (s *savedKeys) Save(ctx context.Context, secret string) error {
	s.saved = append(s.saved, secret)
	return s.Credentials.Save(ctx, secret)
}

// errInterrupted is the error of a question the owner ended with Ctrl-C.
var errInterrupted = errors.New("interrupted")

// interruptedAtTheQuestion is the sign-in dialogue of the owner who presses Ctrl-C at the question.
type interruptedAtTheQuestion struct{ enginetest.Dialogue }

func (*interruptedAtTheQuestion) Ask(context.Context, string, func(context.Context, string) (string, error)) error {
	return errInterrupted
}

// An interrupted sign-in leaves nothing behind.
func TestAnInterruptedSignInKeepsNothingAndAsksTheProviderNothing(t *testing.T) {
	t.Parallel()
	kept, p := &savedKeys{}, &provider{}

	err := native.Login(t.Context(), config(p, kept), &interruptedAtTheQuestion{})

	if !errors.Is(err, errInterrupted) || len(kept.saved) != 0 || len(p.requests) != 0 {
		t.Errorf("Login() = %v, saved %q after %d requests; want %v, nothing saved and no request", err, kept.saved, len(p.requests), errInterrupted)
	}
}

// Pipeline: A refused key is not kept.
// Pipeline: A refused key is shown once and the next one is accepted.
func TestARefusedKeyIsNotKept(t *testing.T) {
	t.Parallel()
	kept := &savedKeys{}
	cfg := adapter.Config{Timeout: time.Minute, Provider: adapter.Provider{URL: "http://provider.invalid", Transport: keyed{accepted: "sk-second"}}, Credentials: kept}
	d := &enginetest.Dialogue{Answers: []string{"sk-first", "sk-second"}}

	err := native.Login(t.Context(), cfg, d)

	if want := []string{"sk-second"}; err != nil || !slices.Equal(kept.saved, want) {
		t.Errorf("Login() = %v and saved %q; want nil and %q", err, kept.saved, want)
	}
	if want := []string{"the provider refused this key"}; !slices.Equal(d.Refused, want) {
		t.Errorf("Login() showed the refusals %q; want %q", d.Refused, want)
	}
}

// Pipeline: Ten refused keys are asked ten times.
func TestTenRefusedKeysAreAskedTenTimes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		kept := &savedKeys{}
		cfg := adapter.Config{Timeout: time.Minute, Provider: adapter.Provider{URL: "http://provider.invalid", Transport: keyed{accepted: "sk-good"}}, Credentials: kept}
		d := &enginetest.Dialogue{Answers: append(slices.Repeat([]string{"sk-bad"}, 10), "sk-good")}
		start := time.Now()

		err := native.Login(t.Context(), cfg, d)

		if err != nil || len(d.Asked) != 11 || len(d.Refused) != 10 || !slices.Equal(kept.saved, []string{"sk-good"}) {
			t.Errorf("Login() = %v after %d answers and %d refusals, saving %q; want nil after 11 and 10, saving the eleventh key",
				err, len(d.Asked), len(d.Refused), kept.saved)
		}
		if passed := time.Since(start); passed != 0 {
			t.Errorf("Login() took %v on the fake clock; want no time", passed)
		}
	})
}

func TestNativeEngineRunsToolCallsConcurrentlyAndKeepsCallOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fastDone := make(chan struct{})
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "slow"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			if idx, ok := tools.CallIndex(ctx); !ok || idx != 0 {
				return tools.Result{}, fmt.Errorf("slow CallIndex = %d, %t; want 0, true", idx, ok)
			}
			<-fastDone
			return tools.Result{Content: "slow-res"}, nil
		})
		mem.Add(tools.Tool{Name: "fast"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			if idx, ok := tools.CallIndex(ctx); !ok || idx != 1 {
				return tools.Result{}, fmt.Errorf("fast CallIndex = %d, %t; want 1, true", idx, ok)
			}
			close(fastDone)
			return tools.Result{Content: "fast-res"}, nil
		})
		p := &provider{bodies: []string{
			stream(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"slow","arguments":"{}"}},{"index":1,"id":"c1","type":"function","function":{"name":"fast","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, used),
			stream(answered("Done.", "stop"), used),
		}}

		reply, err := step(t, p, asked("both", mem))
		if err != nil {
			t.Fatalf("Step(both) = %v; want nil", err)
		}
		wantParts := []dialog.Part{
			{Type: dialog.ToolCall, ID: "c0", Name: "slow", Arguments: json.RawMessage(`{}`)},
			{Type: dialog.ToolResponse, ID: "c0", Name: "slow", Content: "slow-res"},
			{Type: dialog.ToolCall, ID: "c1", Name: "fast", Arguments: json.RawMessage(`{}`)},
			{Type: dialog.ToolResponse, ID: "c1", Name: "fast", Content: "fast-res"},
			{Type: dialog.Text, Content: "Done."},
		}
		if !reflect.DeepEqual(reply.Message.Parts, wantParts) {
			t.Errorf("Step(both) parts = %+v; want %+v", reply.Message.Parts, wantParts)
		}
		msgs := sentMessages(t, p.requests[1])
		if msgs[len(msgs)-2]["tool_call_id"] != "c0" || msgs[len(msgs)-1]["tool_call_id"] != "c1" {
			t.Errorf("Step(both) sent tool messages %+v; want c0 before c1", msgs)
		}
	})
}

func TestNativeEngineToolCallErrorCancelsSiblingCall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		boom := errors.New("core tool failed")
		siblingCancelled := make(chan struct{})
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "waiter"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			<-ctx.Done()
			close(siblingCancelled)
			return tools.Result{}, ctx.Err()
		})
		mem.Add(tools.Tool{Name: "failing"}, func(context.Context, json.RawMessage) (tools.Result, error) {
			synctest.Wait()
			return tools.Result{}, boom
		})
		p := &provider{bodies: []string{
			stream(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","type":"function","function":{"name":"waiter","arguments":"{}"}},{"index":1,"id":"c1","type":"function","function":{"name":"failing","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, used),
		}}

		_, err := step(t, p, asked("fail", mem))
		<-siblingCancelled
		if err == nil {
			t.Fatal("Step(fail) = nil; want error")
		}
	})
}

func TestNativeUsageParsingAndMultiStepAccumulation(t *testing.T) {
	t.Parallel()
	t.Run("single_call_fields", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name      string
			usageJSON string
			want      dialog.Usage
		}{
			{
				name:      "inclusive_prompt_top_level_cache_write_and_reasoning",
				usageJSON: `{"prompt_tokens":1200,"completion_tokens":80,"cache_creation_input_tokens":150,"prompt_tokens_details":{"cached_tokens":900},"completion_tokens_details":{"reasoning_tokens":35}}`,
				want:      dialog.Usage{InputTokens: 1200, OutputTokens: 80, CacheReadInputTokens: 900, CacheCreationInputTokens: 150, ReasoningOutputTokens: 35},
			},
			{
				name:      "nested_cache_creation_when_top_level_zero",
				usageJSON: `{"prompt_tokens":500,"completion_tokens":20,"prompt_tokens_details":{"cached_tokens":200,"cache_creation_input_tokens":100},"completion_tokens_details":{"reasoning_tokens":8}}`,
				want:      dialog.Usage{InputTokens: 500, OutputTokens: 20, CacheReadInputTokens: 200, CacheCreationInputTokens: 100, ReasoningOutputTokens: 8},
			},
			{
				name:      "top_level_cache_creation_takes_precedence_over_nested",
				usageJSON: `{"prompt_tokens":500,"completion_tokens":20,"cache_creation_input_tokens":120,"prompt_tokens_details":{"cached_tokens":200,"cache_creation_input_tokens":999,"cache_write_tokens":888}}`,
				want:      dialog.Usage{InputTokens: 500, OutputTokens: 20, CacheReadInputTokens: 200, CacheCreationInputTokens: 120},
			},
			{
				name:      "nested_cache_creation_takes_precedence_over_openrouter_cache_write",
				usageJSON: `{"prompt_tokens":500,"completion_tokens":20,"prompt_tokens_details":{"cached_tokens":200,"cache_creation_input_tokens":110,"cache_write_tokens":777}}`,
				want:      dialog.Usage{InputTokens: 500, OutputTokens: 20, CacheReadInputTokens: 200, CacheCreationInputTokens: 110},
			},
			{
				name:      "openrouter_cache_write_tokens",
				usageJSON: `{"prompt_tokens":500,"completion_tokens":20,"prompt_tokens_details":{"cached_tokens":200,"cache_write_tokens":90},"completion_tokens_details":{"reasoning_tokens":6}}`,
				want:      dialog.Usage{InputTokens: 500, OutputTokens: 20, CacheReadInputTokens: 200, CacheCreationInputTokens: 90, ReasoningOutputTokens: 6},
			},
			{
				name:      "clamps_input_to_cache_read_plus_cache_write_without_double_count",
				usageJSON: `{"prompt_tokens":20,"completion_tokens":15,"cache_creation_input_tokens":100,"prompt_tokens_details":{"cached_tokens":1000}}`,
				want:      dialog.Usage{InputTokens: 1100, OutputTokens: 15, CacheReadInputTokens: 1000, CacheCreationInputTokens: 100},
			},
			{
				name:      "explicit_zero_usage_keeps_empty_state",
				usageJSON: `{"prompt_tokens":0,"completion_tokens":0}`,
				want:      dialog.Usage{},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				p := &provider{bodies: []string{stream(answered("ok", "stop"), `{"choices":[],"usage":`+tc.usageJSON+`}`)}}
				reply, err := step(t, p, asked("hi", nil))
				if err != nil || reply.Usage != tc.want {
					t.Errorf("Step() usage = %+v, %v; want %+v, nil", reply.Usage, err, tc.want)
				}
			})
		}
	})

	t.Run("multi_iteration_including_joining_and_explicit_zero", func(t *testing.T) {
		t.Parallel()
		p := &provider{bodies: []string{
			stream(
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
				`{"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":20,"cache_creation_input_tokens":30,"prompt_tokens_details":{"cached_tokens":40},"completion_tokens_details":{"reasoning_tokens":7}}}`,
			),
			stream(
				answered("first", "stop"),
				`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":0}}`,
			),
			stream(
				answered("second", "stop"),
				`{"choices":[],"usage":{"prompt_tokens":250,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":100,"cache_creation_input_tokens":60},"completion_tokens_details":{"reasoning_tokens":13}}}`,
			),
		}}
		joining := make(chan dialog.Message, 1)
		req := asked("go", reading())
		req.Joining = joining
		req.Watch = func(m dialog.Message) {
			if m.Text() == "first" && len(joining) == 0 {
				joining <- dialog.TextMessage(dialog.User, "more")
			}
		}
		reply, err := step(t, p, req)
		want := dialog.Usage{InputTokens: 350, OutputTokens: 70, CacheReadInputTokens: 140, CacheCreationInputTokens: 90, ReasoningOutputTokens: 20}
		if err != nil || reply.Usage != want || reply.Joined != 1 {
			t.Errorf("Step() = %+v, %v; want usage %+v and joined 1", reply, err, want)
		}
	})

	t.Run("explicit_zero_across_two_rounds_is_not_marked_unavailable", func(t *testing.T) {
		t.Parallel()
		p := &provider{bodies: []string{
			stream(
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
				`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":0}}`,
			),
			stream(
				answered("done", "stop"),
				`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":0}}`,
			),
		}}
		reply, err := step(t, p, asked("go", reading()))
		if err != nil || reply.Usage != (dialog.Usage{}) {
			t.Errorf("Step() usage = %+v, %v; want zero UsageState=\"\", nil", reply.Usage, err)
		}
	})

	t.Run("first_round_error_reports_unavailable", func(t *testing.T) {
		t.Parallel()
		p := &provider{status: http.StatusInternalServerError, bodies: []string{`{"error":{"message":"boom"}}`}}
		reply, err := step(t, p, asked("hi", nil))
		want := dialog.Usage{UsageState: dialog.UsageUnavailable}
		if err == nil || reply.Usage != want {
			t.Errorf("Step() = %+v, %v; want usage %+v and error", reply.Usage, err, want)
		}
	})

	t.Run("late_error_preserves_prior_usage", func(t *testing.T) {
		t.Parallel()
		round1Usage := dialog.Usage{InputTokens: 100, OutputTokens: 20, CacheReadInputTokens: 40, CacheCreationInputTokens: 30, ReasoningOutputTokens: 5}
		round1 := stream(
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"read","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":20,"cache_creation_input_tokens":30,"prompt_tokens_details":{"cached_tokens":40},"completion_tokens_details":{"reasoning_tokens":5}}}`,
		)
		round2Usage := dialog.Usage{InputTokens: 50, OutputTokens: 10}
		for _, tc := range []struct {
			name      string
			statuses  []int
			round2    string
			wantUsage dialog.Usage
			wantErr   error
		}{
			{
				name:      "http_500",
				statuses:  []int{http.StatusOK, http.StatusInternalServerError},
				round2:    `{"error":{"message":"boom"}}`,
				wantUsage: round1Usage,
			},
			{
				name:      "finish_length",
				round2:    stream(answered("cut", "length"), `{"choices":[],"usage":{"prompt_tokens":50,"completion_tokens":10}}`),
				wantUsage: round1Usage.Add(round2Usage),
				wantErr:   engine.ErrCutOff,
			},
			{
				name:      "no_usage_on_round_2",
				round2:    stream(answered("hi", "stop")),
				wantUsage: round1Usage,
				wantErr:   engine.ErrNoUsage,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				p := &provider{statuses: tc.statuses, bodies: []string{round1, tc.round2}}
				reply, err := step(t, p, asked("go", reading()))
				if err == nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
					t.Fatalf("Step() err = %v; want %v (non-nil)", err, tc.wantErr)
				}
				if reply.Usage != tc.wantUsage {
					t.Errorf("Step() partial usage = %+v; want %+v", reply.Usage, tc.wantUsage)
				}
			})
		}

		t.Run("tool_call_error", func(t *testing.T) {
			t.Parallel()
			mem := toolstest.New()
			mem.Add(tools.Tool{Name: "read"}, func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{}, errors.New("boom")
			})
			reply, err := step(t, &provider{bodies: []string{round1}}, asked("go", mem))
			if err == nil || reply.Usage != round1Usage {
				t.Errorf("Step() = %+v, %v; want usage %+v and error", reply.Usage, err, round1Usage)
			}
		})
	})
}
