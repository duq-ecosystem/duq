package telegram

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Pipeline: Telegram sends the choices as one row of inline buttons.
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

func TestPipelineATextWithChoicesThatDoesNotFitIsOneMessageThatSaysHowMuchIsNotShown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		// text is the text sent, and shown the Markdown of it the message shows before the paragraph of the cut.
		name, text, shown string
		// left is how many characters the message says are not shown.
		left int
	}{
		{name: "cut_at_the_limit", text: strings.Repeat(line+"\n", 40), shown: strings.Repeat(line+"  \n", 32) + strings.Repeat("a", 614), left: 7408},
		// Pipeline: A cut of a text with choices never falls inside a surrogate pair.
		{name: "never_inside_a_surrogate_pair", text: "a" + strings.Repeat("🗑", 20000), shown: "a" + strings.Repeat("🗑", 16354), left: 3646},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, sentMessages())
			if err := ch.SendChoices(t.Context(), "4242", c.text, []channel.Choice{{ID: "engine:claude", Label: "claude"}}); err != nil {
				t.Fatalf("SendChoices of a text of %d units = %v; want nil", len(units(c.text)), err)
			}
			want := map[string]any{
				"chat_id":      float64(4242),
				"rich_message": map[string]any{"markdown": c.shown + "\n\nText cut to fit one message; characters not shown: " + strconv.Itoa(c.left)},
				"reply_markup": decoded(t, `{"inline_keyboard":[[{"text":"claude","callback_data":"ch:engine:claude"}]]}`),
			}
			if calls := r.Calls(); len(calls) != 1 || !reflect.DeepEqual(calls[0].body, want) {
				t.Errorf("SendChoices made %d calls, the first %.300v; want one of %.300v", len(calls), calls, want)
			}
		})
	}
}

func TestSendChoicesRejectsOversizedCallbackData(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	tooLongID := strings.Repeat("x", callbackMaxBytes) // "ch:" + 64 bytes = 67 > 64
	err := c.SendChoices(t.Context(), "4242", "Choose", []channel.Choice{{ID: tooLongID, Label: "Too long"}})
	if !errors.Is(err, channel.ErrRefused) {
		t.Fatalf("SendChoices(oversized id) = %v; want ErrRefused", err)
	}
	if calls := r.Calls(); len(calls) != 0 {
		t.Fatalf("SendChoices(oversized id) made HTTP calls: %+v", calls)
	}
}
