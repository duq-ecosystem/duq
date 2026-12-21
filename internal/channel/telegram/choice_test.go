package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestSendChoicesSendsOneMessageWithOneRowOfButtons(t *testing.T) {
	t.Parallel()
	var methods []string
	var gotBody map[string]any
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		methods = append(methods, req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:])
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("decode request body %s: %v", raw, err)
		}
		return apiResponse(req, http.StatusOK, `{"ok":true,"result":{"message_id":99,"date":1,"chat":{"id":4242,"type":"private"}}}`), nil
	}))

	if err := c.SendChoices(context.Background(), "4242", "Engine: native", []channel.Choice{
		{ID: "engine:claude", Label: "claude"},
		{ID: "engine:antigravity", Label: "antigravity"},
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(methods, []string{"sendRichMessage"}) {
		t.Fatalf("methods = %q, want one sendRichMessage", methods)
	}
	if got := gotBody["chat_id"]; got != float64(4242) {
		t.Errorf("chat_id = %v, want 4242", got)
	}
	wantRich := decoded(t, `{"blocks":[{"type":"paragraph","text":"Engine: native"}]}`)
	if !reflect.DeepEqual(gotBody["rich_message"], wantRich) {
		t.Errorf("rich_message = %#v, want %#v", gotBody["rich_message"], wantRich)
	}
	wantMarkup := map[string]any{
		"inline_keyboard": []any{
			[]any{
				map[string]any{"text": "claude", "callback_data": "ch:engine:claude"},
				map[string]any{"text": "antigravity", "callback_data": "ch:engine:antigravity"},
			},
		},
	}
	if !reflect.DeepEqual(gotBody["reply_markup"], wantMarkup) {
		t.Errorf("reply_markup = %#v, want %#v", gotBody["reply_markup"], wantMarkup)
	}
}

func TestPipelineALongTextWithChoicesIsCutAsAnAnswerIs(t *testing.T) {
	t.Parallel()
	c, sent := richSends(t)

	if err := c.SendChoices(context.Background(), "4242", strings.Repeat(longLine, 40), []channel.Choice{{ID: "engine:claude", Label: "claude"}}); err != nil {
		t.Fatal(err)
	}
	bodies := *sent
	if len(bodies) != 2 {
		t.Fatalf("sendRichMessage called %d times, want 2", len(bodies))
	}
	if markup, ok := bodies[0]["reply_markup"]; ok {
		t.Errorf("first part has reply_markup %#v, want none", markup)
	}
	wantMarkup := decoded(t, `{"inline_keyboard":[[{"text":"claude","callback_data":"ch:engine:claude"}]]}`)
	if !reflect.DeepEqual(bodies[1]["reply_markup"], wantMarkup) {
		t.Errorf("last part reply_markup = %#v, want %#v", bodies[1]["reply_markup"], wantMarkup)
	}
}

func TestAPressOnAChoiceIsHandedToTheCoreAndAnsweredAfter(t *testing.T) {
	t.Parallel()
	var events []string
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		method := req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:]
		if method != "answerCallbackQuery" {
			t.Errorf("method = %q, want answerCallbackQuery", method)
		}
		events = append(events, "answer")
		return apiResponse(req, http.StatusOK, `{"ok":true,"result":true}`), nil
	}))
	update := telego.Update{
		UpdateID: 58,
		CallbackQuery: &telego.CallbackQuery{
			ID:   "cq-58",
			From: telego.User{ID: sender},
			Data: "ch:engine:claude",
			Message: &telego.Message{
				MessageID: 99,
				Date:      1,
				Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			},
		},
	}
	var got channel.Inbound
	if err := c.take(context.Background(), update, func(_ context.Context, m channel.Inbound) error {
		events = append(events, "accept")
		got = m
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := channel.Inbound{ID: "58", Sender: "4242", Address: "4242", Choice: &channel.ChoicePress{ID: "engine:claude"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("accept got %+v (Choice=%+v), want %+v (Choice=%+v)", got, got.Choice, want, want.Choice)
	}
	if !reflect.DeepEqual(events, []string{"accept", "answer"}) {
		t.Errorf("call order = %v, want accept, then answer", events)
	}
}
