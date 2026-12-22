package telegram

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// buttons are the Approve and Reject buttons of the card 7-1.
const buttons = `{"inline_keyboard":[[{"text":"Approve","callback_data":"ap:7-1:1"},{"text":"Reject","callback_data":"ap:7-1:0"}]]}`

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

func TestPipelineACardLongerThanOneMessageIsSentInPartsWithTheButtonsUnderTheLast(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	arguments := strings.Repeat(line+"\n", 40)
	msgID, err := c.SendApproval(t.Context(), "4242", channel.ApprovalCard{ID: "7-1", Tool: "write_note", Description: "Writes a note", Arguments: arguments})
	if err != nil {
		t.Errorf("SendApproval of a long card = %v; want nil", err)
	}
	pre := func(lines int) string {
		return `{"type":"pre","text":"` + strings.Repeat(line+`\n`, lines) + `","language":"json"}`
	}
	want := []any{
		decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[{"type":"paragraph","text":[{"type":"bold","text":"write_note"},`+
			`"\nWrites a note"]},`+pre(32)+`]}}`),
		decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[`+pre(8)+`]},"reply_markup":`+buttons+`}`),
	}
	calls := r.Calls()
	if len(calls) != len(want) {
		t.Fatalf("SendApproval called sendRichMessage %d times; want %d", len(calls), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(calls[i].body, want[i]) {
			t.Errorf("SendApproval sent the part %d %.300v; want %.300v", i, calls[i].body, want[i])
		}
	}
	if msgID != "102" {
		t.Errorf("SendApproval returned the message ID %q; want the last message's %q", msgID, "102")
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

func TestPipelineACardWhoseDescriptionIsLongerThanAMessageIsCutWithinTheLimit(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	card := channel.ApprovalCard{ID: "7-1", Tool: "write_note", Description: strings.Repeat("a", 2*richLimit), Arguments: `{"a":1}`}
	if _, err := c.SendApproval(t.Context(), "4242", card); err != nil {
		t.Errorf("SendApproval of a card with a long description = %v; want nil", err)
	}
	rest := strings.Repeat("a", len("write_note\n"))
	want := decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[{"type":"paragraph","text":"`+rest+`"},{"type":"pre","text":"{\"a\":1}","language":"json"}]},"reply_markup":`+buttons+`}`)
	if calls := r.Calls(); len(calls) != 3 || !reflect.DeepEqual(calls[2].body, want) {
		t.Errorf("SendApproval made the calls %.300v; want two parts of the heading and then the rest of it %.300v", calls, want)
	}
}
