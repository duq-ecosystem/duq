package native

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"pong\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
	resp, err := readStream(strings.NewReader(stream), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resp.reply(); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("reply returned %v, want %v", err, engine.ErrNoUsage)
	}
}

func TestTheProvidersChunksBecomeReports(t *testing.T) {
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
	reply, err := resp.reply()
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
	reply, err := resp.reply()
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestTheProvidersCachedTokensBecomeTheCacheCount(t *testing.T) {
	got := usageReply(t, `{"prompt_tokens":1200,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":1000}}`).Usage
	if want := (dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}); got != want {
		t.Fatalf("the usage is %+v, want %+v", got, want)
	}
}

func TestAUsageWithoutCachedTokensReportsNone(t *testing.T) {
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
	if !slices.Equal(before[:last], after[:last]) {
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
