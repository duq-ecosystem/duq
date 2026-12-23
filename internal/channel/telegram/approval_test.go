package telegram

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// buttons are the Approve and Reject buttons of the card 7-1.
const buttons = `{"inline_keyboard":[[{"text":"Approve","callback_data":"ap:7-1:1"},{"text":"Reject","callback_data":"ap:7-1:0"}]]}`

// Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons.
// Pipeline: A card whose arguments fit shows them whole.
func TestSendApprovalPostsOneCardWithInlineButtons(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		card channel.ApprovalCard
		// paragraph is the JSON of the text of the card's first paragraph.
		paragraph string
	}{
		{
			name:      "with_a_description",
			card:      channel.ApprovalCard{ID: "7-1", Tool: "delete_note", Description: "Deletes a note permanently", Arguments: `{"path":"old.md"}`},
			paragraph: `[{"type":"bold","text":"delete_note"},"\nDeletes a note permanently"]`,
		},
		{
			name:      "without_a_description",
			card:      channel.ApprovalCard{ID: "7-1", Tool: "tool_🗑", Arguments: `{"path":"old.md"}`},
			paragraph: `{"type":"bold","text":"tool_🗑"}`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, sentMessages())
			if msgID, err := ch.SendApproval(t.Context(), "4242", c.card); err != nil || msgID != "101" {
				t.Errorf("SendApproval = %q, %v; want %q, nil", msgID, err, "101")
			}
			want := decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[{"type":"paragraph","text":`+c.paragraph+`},`+
				`{"type":"pre","text":"{\"path\":\"old.md\"}","language":"json"}]},"reply_markup":`+buttons+`}`)
			if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendRichMessage" || !reflect.DeepEqual(calls[0].body, want) {
				t.Errorf("SendApproval made the calls %+v; want one sendRichMessage of %v", calls, want)
			}
		})
	}
}

func TestPipelineACardWhoseArgumentsDoNotFitIsOneMessageThatSaysHowMuchIsNotShown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                   string
		description, arguments string
		// shown is how many characters of the arguments the card shows, and left how many it says are not shown.
		shown, left int
	}{
		{name: "cut_at_the_limit", description: "Writes a note", arguments: strings.Repeat(line+"\n", 40), shown: 32683, left: 7357},
		// Pipeline: A cut of a card's arguments never falls inside a surrogate pair.
		{name: "never_inside_a_surrogate_pair", description: "Writes a note", arguments: strings.Repeat("🗑", 20000), shown: 16341, left: 3659},
		// Pipeline: A card whose description leaves no room shows no arguments.
		{name: "no_room_beside_the_description", description: strings.Repeat("a", richLimit), arguments: `{"path":"old.md"}`, left: 17},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, sentMessages())
			card := channel.ApprovalCard{ID: "7-1", Tool: "write_note", Description: c.description, Arguments: c.arguments}
			if msgID, err := ch.SendApproval(t.Context(), "4242", card); err != nil || msgID != "101" {
				t.Errorf("SendApproval = %q, %v; want %q, nil", msgID, err, "101")
			}
			shown, err := json.Marshal(string([]rune(c.arguments)[:c.shown]))
			if err != nil {
				t.Fatal(err)
			}
			want := decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[{"type":"paragraph","text":[{"type":"bold","text":"write_note"},`+
				`"\n`+c.description+`"]},{"type":"pre","text":`+string(shown)+`,"language":"json"},{"type":"paragraph","text":`+
				`"Arguments cut to fit one message; characters not shown: `+strconv.Itoa(c.left)+`"}]},"reply_markup":`+buttons+`}`)
			if calls := r.Calls(); len(calls) != 1 || !reflect.DeepEqual(calls[0].body, want) {
				t.Errorf("SendApproval made %d calls, the first %.300v; want one of %.300v", len(calls), calls, want)
			}
		})
	}
}

func TestResolveApprovalRemovesTheButtons(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		// status and body are Telegram's answer to the edit.
		status   int
		body     string
		resolved bool
	}{
		{name: "removed", status: http.StatusOK, body: `{"ok":true,"result":true}`, resolved: true},
		// Pipeline: A card resolved twice is resolved.
		{name: "already_removed", status: http.StatusBadRequest, body: `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified: ` +
			`specified new message content and reply markup are exactly the same"}`, resolved: true},
		{name: "another_error", status: http.StatusBadRequest, body: `{"ok":false,"error_code":400,"description":"Bad Request: message to edit not found"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, func(string) (int, string) { return c.status, c.body })
			if err := ch.ResolveApproval(t.Context(), "4242", "99"); (err == nil) != c.resolved {
				t.Errorf("ResolveApproval(%q, %q) answered %s = %v; want an error: %v", "4242", "99", c.body, err, !c.resolved)
			}
			want := decoded(t, `{"chat_id":4242,"message_id":99,"reply_markup":{"inline_keyboard":[]}}`)
			if calls := r.Calls(); len(calls) != 1 || calls[0].method != "editMessageReplyMarkup" || !reflect.DeepEqual(calls[0].body, want) {
				t.Errorf("ResolveApproval made the calls %+v; want one editMessageReplyMarkup of %v", calls, want)
			}
		})
	}
}
