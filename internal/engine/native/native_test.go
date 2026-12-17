package native

import (
	"context"
	"errors"
	"net"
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

// unreachable returns the configuration of a provider whose address is a port nothing listens on, so that a check of
// a key fails at once.
func unreachable(t *testing.T) engine.Config {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return engine.Config{URL: "http://" + addr, Timeout: time.Minute}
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
	d := &answers{given: []string{"sk-sent"}}
	err := Login(t.Context(), unreachable(t), d, engine.Terminal{})
	if want := []string{"API key of the model provider"}; !slices.Equal(d.asked, want) {
		t.Fatalf("the sign-in asked %q, want %q", d.asked, want)
	}
	var dial *net.OpError
	if !errors.As(err, &dial) {
		t.Fatalf("Login returned %v, want the failure of asking the unreachable provider about the key", err)
	}
	if len(d.checked) != 1 || !errors.As(d.checked[0], &dial) {
		t.Errorf("the dialogue's checks ended with %v, want the one check of the key", d.checked)
	}
}
