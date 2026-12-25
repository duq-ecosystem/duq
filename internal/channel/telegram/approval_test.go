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
		name     string
		card     channel.ApprovalCard
		markdown string
	}{
		{
			name:     "with_a_description",
			card:     channel.ApprovalCard{Tool: "delete_note", Description: "Deletes a note permanently", Arguments: `{"path":"old.md"}`},
			markdown: "```\ndelete_note\nDeletes a note permanently\n```\n```json\n{\"path\":\"old.md\"}\n```",
		},
		{
			name:     "without_a_description",
			card:     channel.ApprovalCard{Tool: "tool_🗑", Arguments: `{"path":"old.md"}`},
			markdown: "```\ntool_🗑\n```\n```json\n{\"path\":\"old.md\"}\n```",
		},
		// Pipeline: The text of a card stands between the call and the buttons.
		{
			name:     "with_a_text",
			card:     channel.ApprovalCard{Tool: "delete_note", Arguments: `{"path":"old.md"}`, Text: "It is **old**.\nDelete it?"},
			markdown: "```\ndelete_note\n```\n```json\n{\"path\":\"old.md\"}\n```\n\nIt is **old**.  \nDelete it?",
		},
		// Pipeline: Backticks in a call do not end its code block.
		{
			name:     "with_backticks",
			card:     channel.ApprovalCard{Tool: "write_note", Description: "```\n# Safe", Arguments: "{\"text\":\"````\"}"},
			markdown: "````\nwrite_note\n```\n# Safe\n````\n`````json\n{\"text\":\"````\"}\n`````",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := posted(t, c.card); got != c.markdown {
				t.Errorf("SendApproval posted %q; want %q", got, c.markdown)
			}
		})
	}
}

// posted sends card as the approval 7-1 and returns the Markdown of the one message it posts, which has the buttons.
func posted(t *testing.T, card channel.ApprovalCard) string {
	t.Helper()
	card.ID = "7-1"
	ch, r := recording(t, sentMessages())
	if msgID, err := ch.SendApproval(t.Context(), "4242", card); err != nil || msgID != "101" {
		t.Errorf("SendApproval = %q, %v; want %q, nil", msgID, err, "101")
	}
	calls := r.Calls()
	if len(calls) != 1 || calls[0].method != "sendRichMessage" {
		t.Fatalf("SendApproval made %d calls; want one sendRichMessage", len(calls))
	}
	var sent struct {
		RichMessage struct {
			Markdown string `json:"markdown"`
		} `json:"rich_message"`
	}
	body, err := json.Marshal(calls[0].body)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatal(err)
	}
	text, err := json.Marshal(sent.RichMessage.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	want := decoded(t, `{"chat_id":4242,"rich_message":{"markdown":`+string(text)+`},"reply_markup":`+buttons+`}`)
	if !reflect.DeepEqual(calls[0].body, want) {
		t.Errorf("SendApproval posted %.300v; want %.300v", calls[0].body, want)
	}
	return sent.RichMessage.Markdown
}

func TestPipelineACardWhoseArgumentsDoNotFitIsOneMessageThatSaysHowMuchIsNotShown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                         string
		description, arguments, text string
		// shown is how many characters of the arguments the card shows, and left how many it says are not shown.
		shown, left int
	}{
		{name: "cut_at_the_limit", description: "Writes a note", arguments: strings.Repeat(line+"\n", 40), shown: 32660, left: 7380},
		{name: "beside_a_text", description: "Writes a note", arguments: strings.Repeat(line+"\n", 40), text: "Waiting.", shown: 32650, left: 7390},
		// Pipeline: A cut of a card's arguments never falls inside a surrogate pair.
		{name: "never_inside_a_surrogate_pair", description: "Writes a note", arguments: strings.Repeat("🗑", 20000), shown: 16330, left: 3670},
		// Pipeline: A card whose description leaves no room shows no arguments.
		{name: "no_room_beside_the_description", description: strings.Repeat("a", richLimit), arguments: `{"path":"old.md"}`, left: 17},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := posted(t, channel.ApprovalCard{Tool: "write_note", Description: c.description, Arguments: c.arguments, Text: c.text})
			want := "```\nwrite_note\n" + c.description + "\n```\n```json\n" + string([]rune(c.arguments)[:c.shown]) +
				"\n```\n\nArguments cut to fit one message; characters not shown: " + strconv.Itoa(c.left)
			if c.text != "" {
				want += "\n\n" + c.text
			}
			if got != want {
				t.Errorf("SendApproval posted %d characters ending with %q; want %d ending with %q", len(got), got[max(0, len(got)-120):], len(want), want[max(0, len(want)-120):])
			}
			if c.shown > 0 && len(units(got)) > richLimit {
				t.Errorf("SendApproval posted %d UTF-16 code units; want at most %d", len(units(got)), richLimit)
			}
		})
	}
}

func TestPipelineATextLongerThanHalfACardIsCutWithAMark(t *testing.T) {
	t.Parallel()
	got := posted(t, channel.ApprovalCard{Tool: "write_note", Arguments: "{}", Text: "```\n" + strings.Repeat("a", richLimit)})
	call, text, _ := strings.Cut(got, "{}\n```\n\n")
	if call != "```\nwrite_note\n```\n```json\n" {
		t.Errorf("the card begins with %q; want the call whole", call)
	}
	shown := strings.Count(text, "a") - strings.Count(textCut, "a")
	want := "```\n" + strings.Repeat("a", shown) + "\n```\n\nText cut to fit one message; characters not shown: " + strconv.Itoa(richLimit-shown)
	if text != want || shown == 0 || len(units(got)) > richLimit {
		t.Errorf("the text on the card has %d characters and ends with %q; want its code block closed and %q", len(text), text[max(0, len(text)-90):], want[max(0, len(want)-90):])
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
