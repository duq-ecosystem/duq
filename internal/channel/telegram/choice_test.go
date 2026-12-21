package telegram

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestSendChoicesSendsOneMessageWithOneRowOfButtons(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if err := c.SendChoices(t.Context(), "4242", "Engine: native", []channel.Choice{
		{ID: "engine:claude", Label: "claude"},
		{ID: "engine:antigravity", Label: "antigravity"},
	}); err != nil {
		t.Fatal(err)
	}
	want := decoded(t, `{"chat_id":4242,"rich_message":{"markdown":"Engine: native"},`+
		`"reply_markup":{"inline_keyboard":[[{"text":"claude","callback_data":"ch:engine:claude"},`+
		`{"text":"antigravity","callback_data":"ch:engine:antigravity"}]]}}`)
	if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendRichMessage" || !reflect.DeepEqual(calls[0].body, want) {
		t.Fatalf("the calls are %+v, want one sendRichMessage of %v", calls, want)
	}
}

func TestPipelineALongTextWithChoicesIsCutAsAnAnswerIs(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if err := c.SendChoices(t.Context(), "4242", strings.Repeat(line+"\n", 40), []channel.Choice{{ID: "engine:claude", Label: "claude"}}); err != nil {
		t.Fatal(err)
	}
	calls := r.Calls()
	if len(calls) != 2 {
		t.Fatalf("sendRichMessage called %d times, want 2", len(calls))
	}
	if markup, ok := calls[0].body["reply_markup"]; ok {
		t.Errorf("first part has reply_markup %#v, want none", markup)
	}
	wantMarkup := decoded(t, `{"inline_keyboard":[[{"text":"claude","callback_data":"ch:engine:claude"}]]}`)
	if !reflect.DeepEqual(calls[1].body["reply_markup"], wantMarkup) {
		t.Errorf("last part reply_markup = %#v, want %#v", calls[1].body["reply_markup"], wantMarkup)
	}
}

func TestAPressOnAChoiceIsHandedToTheCoreAndAnsweredAfter(t *testing.T) {
	t.Parallel()
	var events []string
	c, _ := recording(t, func(method string) (int, string) {
		events = append(events, method)
		return http.StatusOK, `{"ok":true,"result":true}`
	})
	var got channel.Inbound
	if err := c.take(t.Context(), press(58, "ch:engine:claude"), func(_ context.Context, m channel.Inbound) error {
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
	if !reflect.DeepEqual(events, []string{"accept", "answerCallbackQuery"}) {
		t.Errorf("call order = %v, want accept, then answerCallbackQuery", events)
	}
}

// press is the update of the owner's press on a button whose callback data is data, in the private chat.
func press(updateID int, data string) telego.Update {
	return telego.Update{UpdateID: updateID, CallbackQuery: &telego.CallbackQuery{
		ID:      "cq-" + data,
		From:    telego.User{ID: sender},
		Data:    data,
		Message: &telego.Message{MessageID: 99, Date: 1, Chat: telego.Chat{ID: sender, Type: telego.ChatTypePrivate}},
	}}
}
