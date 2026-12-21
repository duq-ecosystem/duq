package telegram

import (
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
		t.Fatalf("SendChoices(%q, %q) = %v; want nil", "4242", "Engine: native", err)
	}
	want := decoded(t, `{"chat_id":4242,"rich_message":{"markdown":"Engine: native"},`+
		`"reply_markup":{"inline_keyboard":[[{"text":"claude","callback_data":"ch:engine:claude"},`+
		`{"text":"antigravity","callback_data":"ch:engine:antigravity"}]]}}`)
	if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendRichMessage" || !reflect.DeepEqual(calls[0].body, want) {
		t.Errorf("SendChoices made the calls %+v; want one sendRichMessage of %v", calls, want)
	}
}

func TestPipelineALongTextWithChoicesIsCutAsAnAnswerIs(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if err := c.SendChoices(t.Context(), "4242", strings.Repeat(line+"\n", 40), []channel.Choice{{ID: "engine:claude", Label: "claude"}}); err != nil {
		t.Fatalf("SendChoices of a long text = %v; want nil", err)
	}
	calls := r.Calls()
	if len(calls) != 2 {
		t.Fatalf("SendChoices called sendRichMessage %d times; want 2", len(calls))
	}
	if markup, ok := calls[0].body["reply_markup"]; ok {
		t.Errorf("SendChoices sent the first part with reply_markup %#v; want none", markup)
	}
	wantMarkup := decoded(t, `{"inline_keyboard":[[{"text":"claude","callback_data":"ch:engine:claude"}]]}`)
	if !reflect.DeepEqual(calls[1].body["reply_markup"], wantMarkup) {
		t.Errorf("SendChoices sent the last part with reply_markup %#v; want %#v", calls[1].body["reply_markup"], wantMarkup)
	}
}

func TestAPressOnAChoiceIsHandedToTheCoreAndAnsweredAfter(t *testing.T) {
	t.Parallel()
	r := receive(t, nil, nil, press(58, "ch:engine:claude"))
	want := []channel.Inbound{{ID: "58", Sender: "4242", Address: "4242", Press: channel.ChoicePress{ID: "engine:claude"}}}
	if r.err != nil || !reflect.DeepEqual(r.accepted, want) {
		t.Errorf("Receive returned %v and accept got %+v; want nil and %+v", r.err, r.accepted, want)
	}
	if want := []string{"getUpdates", "accept", "answerCallbackQuery", "getUpdates"}; !reflect.DeepEqual(r.events, want) {
		t.Errorf("Receive's order is %v; want %v", r.events, want)
	}
	if last := r.calls[len(r.calls)-1]; last.method != "getUpdates" || last.body["offset"] != float64(59) {
		t.Errorf("Receive's last call is %s from %v; want getUpdates from %d", last.method, last.body["offset"], 59)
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
