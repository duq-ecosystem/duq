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

func TestSendApprovalPostsCardWithInlineButtons(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	msgID, err := c.SendApproval(t.Context(), "4242", channel.ApprovalCard{
		ID: "7-1", Tool: "delete_note", Description: "Deletes a note permanently", Arguments: `{"path":"old.md"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if msgID != "101" {
		t.Fatalf("SendApproval returned message ID %q, want %q", msgID, "101")
	}
	want := decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[{"type":"paragraph","text":[{"type":"bold","text":"delete_note"},`+
		`"\nDeletes a note permanently"]},{"type":"pre","text":"{\"path\":\"old.md\"}","language":"json"}]},"reply_markup":`+buttons+`}`)
	if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendRichMessage" || !reflect.DeepEqual(calls[0].body, want) {
		t.Fatalf("the calls are %+v, want one sendRichMessage of %v", calls, want)
	}
}

func TestSendApprovalOmitsAnEmptyDescription(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if _, err := c.SendApproval(t.Context(), "4242", channel.ApprovalCard{ID: "8-1", Tool: "tool_🗑", Arguments: `{"a":1}`}); err != nil {
		t.Fatal(err)
	}
	want := decoded(t, `{"blocks":[{"type":"paragraph","text":{"type":"bold","text":"tool_🗑"}},`+
		`{"type":"pre","text":"{\"a\":1}","language":"json"}]}`)
	if got := r.Calls()[0].body["rich_message"]; !reflect.DeepEqual(got, want) {
		t.Errorf("rich_message = %#v, want %#v", got, want)
	}
}

func TestSendApprovalRejectsInvalidAddress(t *testing.T) {
	t.Parallel()
	if _, err := unreachable(t).SendApproval(t.Context(), "not-a-chat", channel.ApprovalCard{ID: "1-1", Tool: "x"}); err == nil {
		t.Fatal("SendApproval returned nil for an invalid chat address")
	}
}

func TestPipelineACardLongerThanOneMessageIsSentInPartsWithTheButtonsUnderTheLast(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	arguments := strings.Repeat(line+"\n", 40)
	msgID, err := c.SendApproval(t.Context(), "4242", channel.ApprovalCard{ID: "7-1", Tool: "write_note", Description: "Writes a note", Arguments: arguments})
	if err != nil {
		t.Fatal(err)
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
		t.Fatalf("sendRichMessage called %d times, want %d", len(calls), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(calls[i].body, want[i]) {
			t.Errorf("part %d is %.300v, want %.300v", i, calls[i].body, want[i])
		}
	}
	if msgID != "102" {
		t.Errorf("SendApproval returned message ID %q, want the last message's %q", msgID, "102")
	}
}

func TestResolveApprovalRemovesInlineKeyboard(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if err := c.ResolveApproval(t.Context(), "4242", "99"); err != nil {
		t.Fatal(err)
	}
	want := decoded(t, `{"chat_id":4242,"message_id":99,"reply_markup":{"inline_keyboard":[]}}`)
	if calls := r.Calls(); len(calls) != 1 || calls[0].method != "editMessageReplyMarkup" || !reflect.DeepEqual(calls[0].body, want) {
		t.Fatalf("the calls are %+v, want one editMessageReplyMarkup of %v", calls, want)
	}
}

func TestResolveApprovalTreatsNotModifiedAsNil(t *testing.T) {
	t.Parallel()
	c, _ := recording(t, func(string) (int, string) {
		return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified: ` +
			`specified new message content and reply markup are exactly the same"}`
	})
	if err := c.ResolveApproval(t.Context(), "4242", "99"); err != nil {
		t.Fatalf("ResolveApproval returned %v for message is not modified, want nil", err)
	}
}

func TestResolveApprovalPropagatesOtherErrors(t *testing.T) {
	t.Parallel()
	c, _ := recording(t, func(string) (int, string) {
		return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message to edit not found"}`
	})
	if err := c.ResolveApproval(t.Context(), "4242", "99"); err == nil {
		t.Fatal("ResolveApproval returned nil for message to edit not found")
	}
}

func TestResolveApprovalRejectsInvalidAddressOrMessageID(t *testing.T) {
	t.Parallel()
	c := unreachable(t)
	if err := c.ResolveApproval(t.Context(), "bad", "99"); err == nil {
		t.Error("ResolveApproval returned nil for invalid chat address")
	}
	if err := c.ResolveApproval(t.Context(), "4242", "bad"); err == nil {
		t.Error("ResolveApproval returned nil for invalid message identifier")
	}
}

func TestPipelineACardWhoseDescriptionIsLongerThanAMessageIsCutWithinTheLimit(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	card := channel.ApprovalCard{ID: "7-1", Tool: "write_note", Description: strings.Repeat("a", 2*richLimit), Arguments: `{"a":1}`}
	if _, err := c.SendApproval(t.Context(), "4242", card); err != nil {
		t.Fatal(err)
	}
	rest := strings.Repeat("a", len("write_note\n"))
	want := decoded(t, `{"chat_id":4242,"rich_message":{"blocks":[{"type":"paragraph","text":"`+rest+`"},{"type":"pre","text":"{\"a\":1}","language":"json"}]},"reply_markup":`+buttons+`}`)
	if calls := r.Calls(); len(calls) != 3 || !reflect.DeepEqual(calls[2].body, want) {
		t.Fatalf("the calls are %.300v, want two parts of the heading and then the rest of it with the arguments and the buttons", calls)
	}
}
