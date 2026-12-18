package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/inbox/inboxtest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

// discard is the log of the agents of these tests.
var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// owner is the Telegram identifier and chat of the owner in these tests.
const owner = "4242"

// unreachableTransport is an HTTP transport through which no request reaches a server.
type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to the platform")
}

// refusingChannel returns a Telegram channel whose every call fails before it reaches Telegram.
func refusingChannel(t *testing.T) *telegram.Channel {
	t.Helper()
	ch, err := telegram.New(telegram.Config{
		Token:       "1:" + strings.Repeat("a", 35), // the form of a bot token, of no bot
		APIURL:      "http://bot-api.invalid",
		PollTimeout: 50,
		Transport:   unreachableTransport{},
	}, discard)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// paired returns an identity in memory with the owner paired in Telegram.
func paired(t *testing.T) *identitytest.Identity {
	t.Helper()
	ids := identitytest.New()
	if _, err := ids.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: owner, Address: owner}); err != nil {
		t.Fatal(err)
	}
	return ids
}

// current is the version of the agents of these tests that do not look at the greeting of a version.
var current = Version{Name: "1.2.3.4", Notes: func(string) ([]Note, error) {
	return []Note{{Version: "1.2.3.4", Text: "Reads voice messages."}}, nil
}}

// appendEvent appends one event and returns its seq.
func appendEvent(t *testing.T, j journal.Journal, e journal.Event) int64 {
	t.Helper()
	ctx := context.Background()
	if err := j.Append(ctx, e); err != nil {
		t.Fatal(err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	return events[len(events)-1].Seq
}

// mustEvent returns the event of the turn with the data.
func mustEvent(t *testing.T, turn int64, eventType string, data any) journal.Event {
	t.Helper()
	e, err := event(turn, eventType, data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// types returns the types of the events of the journal, in order.
func types(t *testing.T, j journal.Journal) []string {
	t.Helper()
	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func TestCoreWithoutAnOwnerDoesNotStart(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := refusingChannel(t)
	a := New(discard, nil, j, nil, identitytest.New(), Limits{Tokens: 1}, current, ch.Name(), ch)

	err := a.Start(context.Background())
	if err == nil || err.Error() != "no owner is paired; run the install command on the server" {
		t.Fatalf("Start returned %v, want the error that no owner is paired", err)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestUndeliveredAnswerStopsTheCore(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := refusingChannel(t)
	input := mustEvent(t, 0, inputReceived, inputData{
		Channel: ch.Name(),
		Address: owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "one"}}},
	})
	input.Origin = "telegram:1"
	seq := appendEvent(t, j, input)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "answer"}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	a := New(discard, nil, j, nil, paired(t), Limits{Tokens: 100}, current, ch.Name(), ch)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	if err := a.advance(ctx); err == nil {
		t.Fatal("advance returned nil although the answer could not be sent")
	}
	if got := types(t, j); got[len(got)-1] != turnFinished {
		t.Fatalf("the journal holds %v, want it to end with %s", got, turnFinished)
	}
}

func TestASilentAnswerNeedsNoChannel(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	ch := refusingChannel(t)
	input := mustEvent(t, 0, inputReceived, inputData{
		Channel: ch.Name(),
		Address: owner,
		Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "one"}}},
	})
	input.Origin = "telegram:1"
	seq := appendEvent(t, j, input)
	appendEvent(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	appendEvent(t, j, mustEvent(t, seq, modelReplied, repliedData{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: silence}}},
		Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
	}))
	appendEvent(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	a := New(discard, nil, j, nil, paired(t), Limits{Tokens: 100}, current, ch.Name(), ch)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}

	if err := a.advance(ctx); err != nil {
		t.Fatalf("advance returned %v, want nothing sent and no error", err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Type != answerWithheld || last.Turn != seq || string(last.Data) != "{}" {
		t.Fatalf("the journal ends with %s of turn %d holding %s, want %s of turn %d holding {}", last.Type, last.Turn, last.Data, answerWithheld, seq)
	}
}

func TestMessageOfAStrangerIsNotKept(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	in := inboxtest.New()
	ch := refusingChannel(t)
	a := New(discard, nil, j, in, paired(t), Limits{Tokens: 100}, current, ch.Name(), ch)

	err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"})

	if err == nil || !strings.Contains(err.Error(), "send the stranger's reply") || !strings.Contains(err.Error(), "sendRichMessage") {
		t.Fatalf("accept returned %v, want the error of sending the stranger's reply", err)
	}
	if n := len(in.Stored()); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestABareStartOfTheOwnerStartsNoTurn(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	in := inboxtest.New()
	ch := refusingChannel(t)
	a := New(discard, nil, j, in, paired(t), Limits{Tokens: 100}, current, ch.Name(), ch)

	err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/start", Command: channel.Start})

	if err != nil {
		t.Fatalf("accept returned %v, want the start signal confirmed with nothing sent", err)
	}
	if n := len(in.Stored()); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestAStartOfAStrangerGetsTheStrangersReply(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	in := inboxtest.New()
	ch := refusingChannel(t)
	a := New(discard, nil, j, in, paired(t), Limits{Tokens: 100}, current, ch.Name(), ch)

	err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/start", Command: channel.Start})

	if err == nil || !strings.Contains(err.Error(), "send the stranger's reply") {
		t.Fatalf("accept returned %v, want the error of sending the stranger's reply", err)
	}
	if n := len(in.Stored()); n != 0 {
		t.Fatalf("the inbox holds %d inputs, want none", n)
	}
	if got := types(t, j); len(got) != 0 {
		t.Fatalf("the journal holds %v, want nothing", got)
	}
}

func TestAnUndeclaredCommandOfTheOwnerEntersTheInbox(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	in := inboxtest.New()
	ch := refusingChannel(t)
	a := New(discard, nil, j, in, paired(t), Limits{Tokens: 100}, current, ch.Name(), ch)

	if err := a.accept(context.Background(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/help"}); err != nil {
		t.Fatal(err)
	}
	if n := len(in.Stored()); n != 1 {
		t.Fatalf("the inbox holds %d inputs, want the command", n)
	}
}

func TestTheInputOfTheOwnerNamesTheOwner(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	in := inboxtest.New()
	ch := refusingChannel(t)
	ids := paired(t)
	user, _, _, err := ids.Owner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a := New(discard, nil, j, in, ids, Limits{Tokens: 100}, current, ch.Name(), ch)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	consumed := make(chan error, 1)
	go func() { consumed <- a.consume(ctx) }()

	if err := a.accept(ctx, ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.wake:
	case err := <-consumed:
		t.Fatalf("consume ended with %v before the input reached the journal", err)
	}
	stop()
	if err := <-consumed; err != nil {
		t.Fatal(err)
	}

	events, err := j.Read(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != inputReceived || events[0].Origin != "telegram:7" {
		t.Fatalf("the journal holds %+v, want one input.received of telegram:7", events)
	}
	var data struct {
		User string `json:"user"`
	}
	if err := json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.User != user.ID {
		t.Fatalf("the input.received names the user %q, want the owner %q", data.User, user.ID)
	}
}
