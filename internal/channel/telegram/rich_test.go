package telegram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestSendReplyParametersChoicesAndMultipart(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())

	longLabel := strings.Repeat("🦆", 20) // 80 UTF-8 bytes; "say:" + label exceeds 64 bytes
	msgID, err := c.SendReply(t.Context(), "4242", channel.Reply{
		Text:    "Line 1\nLine 2",
		ReplyTo: "77",
		Quote:   "exact quote",
		Effect:  "eff-1",
		Choices: []channel.Choice{
			{Label: longLabel},
			{ID: "say:done", Label: "Done"},
			{ID: "opt:1", Label: "Opt 1"},
		},
	})
	if err != nil || msgID != "101" {
		t.Fatalf("SendReply = %q, %v; want %q, nil", msgID, err, "101")
	}
	calls := r.Calls()
	if len(calls) != 1 || calls[0].method != "sendRichMessage" {
		t.Fatalf("SendReply calls = %+v; want 1 sendRichMessage", calls)
	}
	body := calls[0].body
	if body["message_effect_id"] != "eff-1" {
		t.Errorf("message_effect_id = %v; want eff-1", body["message_effect_id"])
	}
	wantRP := decoded(t, `{"message_id":77,"quote":"exact quote","allow_sending_without_reply":true}`)
	if !reflect.DeepEqual(body["reply_parameters"], wantRP) {
		t.Errorf("reply_parameters = %+v; want %+v", body["reply_parameters"], wantRP)
	}
	markup, ok := body["reply_markup"].(map[string]any)
	if !ok {
		t.Fatalf("reply_markup missing: %+v", body)
	}
	rows, ok := markup["inline_keyboard"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("inline_keyboard = %+v; want 1 row", markup["inline_keyboard"])
	}
	row, ok := rows[0].([]any)
	if !ok || len(row) != 3 {
		t.Fatalf("row = %+v; want 3 buttons", rows[0])
	}
	btn0, ok := row[0].(map[string]any)
	if !ok {
		t.Fatalf("btn0 = %T; want map[string]any", row[0])
	}
	cb0, ok := btn0["callback_data"].(string)
	if !ok || len(cb0) > callbackMaxBytes || !utf8.ValidString(cb0) || !strings.HasPrefix(cb0, "say:") {
		t.Errorf("btn0 callback_data = %q (ok=%t len=%d valid=%t); want <=64 valid UTF-8 with say: prefix", cb0, ok, len(cb0), utf8.ValidString(cb0))
	}
	btn1, ok := row[1].(map[string]any)
	if !ok || btn1["callback_data"] != "say:done" {
		t.Errorf("btn1 = %+v; want callback_data=say:done", row[1])
	}
	btn2, ok := row[2].(map[string]any)
	if !ok || btn2["callback_data"] != "ch:opt:1" {
		t.Errorf("btn2 = %+v; want callback_data=ch:opt:1", row[2])
	}

	// Multi-part reply returns last message ID and attaches markup/effect to last part.
	cMulti, rMulti := recording(t, sentMessages())
	longText := strings.Repeat(line+"\n", 40)
	lastID, err := cMulti.SendReply(t.Context(), "4242", channel.Reply{
		Text:    longText,
		ReplyTo: "12",
		Effect:  "eff-2",
		Choices: []channel.Choice{{Label: "Next"}},
	})
	if err != nil || lastID != "102" {
		t.Fatalf("multi SendReply = %q, %v; want 102, nil", lastID, err)
	}
	multiCalls := rMulti.Calls()
	if len(multiCalls) != 2 {
		t.Fatalf("multi SendReply made %d calls; want 2", len(multiCalls))
	}
	if multiCalls[0].body["reply_parameters"] == nil || multiCalls[0].body["reply_markup"] != nil {
		t.Errorf("part 0 = %+v; want reply_parameters without reply_markup", multiCalls[0].body)
	}
	if multiCalls[1].body["reply_markup"] == nil || multiCalls[1].body["message_effect_id"] != "eff-2" {
		t.Errorf("part 1 = %+v; want reply_markup and message_effect_id", multiCalls[1].body)
	}
}

func TestTruncateUTF8Bytes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		in   string
		max  int
		want string
	}{
		{name: "fits", in: "say:ok", max: 64, want: "say:ok"},
		{name: "ascii_exact", in: strings.Repeat("a", 65), max: 64, want: strings.Repeat("a", 64)},
		{name: "2byte_boundary", in: strings.Repeat("a", 63) + "é", max: 64, want: strings.Repeat("a", 63)},
		{name: "4byte_boundary", in: strings.Repeat("a", 62) + "🦆z", max: 64, want: strings.Repeat("a", 62)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := truncateUTF8Bytes(tc.in, tc.max)
			if got != tc.want || len(got) > tc.max || !utf8.ValidString(got) {
				t.Errorf("truncateUTF8Bytes = %q (len=%d); want %q", got, len(got), tc.want)
			}
		})
	}
}

func TestRichActionsAndStickersAndMediaOptions(t *testing.T) {
	t.Parallel()
	c, r := recording(t, func(method string) (int, string) {
		switch method {
		case "sendPoll", "sendSticker", "sendAnimation", "sendPhoto", "sendDocument":
			return http.StatusOK, `{"ok":true,"result":{"message_id":205,"date":1,"chat":{"id":4242,"type":"private"}}}`
		case "editMessageText":
			return http.StatusOK, `{"ok":true,"result":{"message_id":88,"date":1,"chat":{"id":4242,"type":"private"}}}`
		case "getStickerSet":
			return http.StatusOK, `{"ok":true,"result":{"name":"duq_set","title":"Duq","sticker_type":"regular","stickers":[{"file_id":"f1","file_unique_id":"u1","type":"regular","width":512,"height":512,"emoji":"🦆","is_animated":false,"is_video":true}]}}`
		default:
			return http.StatusOK, acknowledged
		}
	})

	if err := c.React(t.Context(), "4242", "88", "🔥"); err != nil {
		t.Fatalf("React(set) = %v", err)
	}
	if err := c.React(t.Context(), "4242", "88", ""); err != nil {
		t.Fatalf("React(clear) = %v", err)
	}
	if err := c.Edit(t.Context(), "4242", "88", "Edited **md**"); err != nil {
		t.Fatalf("Edit = %v", err)
	}
	if err := c.Pin(t.Context(), "4242", "88", false); err != nil {
		t.Fatalf("Pin = %v", err)
	}
	if err := c.Pin(t.Context(), "4242", "88", true); err != nil {
		t.Fatalf("Unpin = %v", err)
	}
	if err := c.Delete(t.Context(), "4242", "88"); err != nil {
		t.Fatalf("Delete = %v", err)
	}
	pollID, err := c.SendPoll(t.Context(), "4242", channel.Poll{Question: "Lunch?", Options: []string{"Tacos", "Sushi"}, Anonymous: false, Multiple: true, ReplyTo: "88"})
	if err != nil || pollID != "205" {
		t.Fatalf("SendPoll = %q, %v; want 205, nil", pollID, err)
	}
	if err := c.SendAction(t.Context(), "4242", "typing"); err != nil {
		t.Fatalf("SendAction = %v", err)
	}
	stickers, err := c.StickerSet(t.Context(), "duq_set")
	if err != nil || !slices.Equal(stickers, []channel.Sticker{{FileID: "f1", Emoji: "🦆", SetName: "duq_set", Video: true}}) {
		t.Fatalf("StickerSet = %+v, %v", stickers, err)
	}
	stkID, err := c.SendSticker(t.Context(), "4242", "f1", "88")
	if err != nil || stkID != "205" {
		t.Fatalf("SendSticker = %q, %v; want 205, nil", stkID, err)
	}
	animID1, err := c.SendAnimation(t.Context(), "4242", channel.Attachment{}, "anim-id", "cap", "88")
	if err != nil || animID1 != "205" {
		t.Fatalf("SendAnimation(fileID) = %q, %v; want 205, nil", animID1, err)
	}
	animID2, err := c.SendAnimation(t.Context(), "4242", channel.Attachment{Name: "wave.gif", Data: []byte("GIF89a")}, "", "cap", "")
	if err != nil || animID2 != "205" {
		t.Fatalf("SendAnimation(upload) = %q, %v; want 205, nil", animID2, err)
	}
	if err := c.SendPhotoOptions(t.Context(), "4242", channel.Attachment{Name: "s.png", Data: []byte("png")}, channel.PhotoOptions{Caption: "secret", Spoiler: true, ReplyTo: "88"}); err != nil {
		t.Fatalf("SendPhotoOptions = %v", err)
	}
	if err := c.SendDocumentOptions(t.Context(), "4242", channel.Attachment{Name: "d.txt", Data: []byte("txt")}, channel.DocumentOptions{Caption: "doc", ReplyTo: "88"}); err != nil {
		t.Fatalf("SendDocumentOptions = %v", err)
	}

	calls := r.Calls()
	wantMethods := []string{
		"setMessageReaction", "setMessageReaction", "editMessageText",
		"pinChatMessage", "unpinChatMessage", "deleteMessage", "sendPoll", "sendChatAction",
		"getStickerSet", "sendSticker", "sendAnimation", "sendAnimation",
		"sendPhoto", "sendDocument",
	}
	if len(calls) != len(wantMethods) {
		t.Fatalf("got %d calls; want %d", len(calls), len(wantMethods))
	}
	for i, m := range wantMethods {
		if calls[i].method != m {
			t.Errorf("call[%d].method = %q; want %q", i, calls[i].method, m)
		}
	}
	if calls[0].body["reaction"] == nil || calls[1].body["reaction"] != nil {
		t.Errorf("React calls = %+v, %+v; want reaction on 0 and none on 1", calls[0].body, calls[1].body)
	}
	if calls[12].body["has_spoiler"] != "true" {
		t.Errorf("SendPhotoOptions has_spoiler = %v; want true", calls[12].body["has_spoiler"])
	}
}

func TestRichErrorClassificationAndValidation(t *testing.T) {
	t.Parallel()
	// Invalid inputs fail with ErrRefused without hitting HTTP.
	chRec, rec := recording(t, sentMessages())
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"bad_addr_reply", func() error { _, err := chRec.SendReply(t.Context(), "abc", channel.Reply{Text: "hi"}); return err }()},
		{"bad_replyto_reply", func() error {
			_, err := chRec.SendReply(t.Context(), "42", channel.Reply{Text: "hi", ReplyTo: "bad"})
			return err
		}()},
		{"bad_msgid_react", chRec.React(t.Context(), "42", "0", "👍")},
		{"bad_msgid_edit", chRec.Edit(t.Context(), "42", "bad", "x")},
		{"bad_msgid_pin", chRec.Pin(t.Context(), "42", "-1", false)},
		{"bad_addr_delete", chRec.Delete(t.Context(), "abc", "10")},
		{"bad_msgid_delete", chRec.Delete(t.Context(), "42", "0")},
		{"empty_poll", func() error { _, err := chRec.SendPoll(t.Context(), "42", channel.Poll{}); return err }()},
		{"empty_action", chRec.SendAction(t.Context(), "42", "")},
		{"empty_stickerset", func() error { _, err := chRec.StickerSet(t.Context(), ""); return err }()},
		{"empty_sticker", func() error { _, err := chRec.SendSticker(t.Context(), "42", "", ""); return err }()},
		{"empty_animation", func() error {
			_, err := chRec.SendAnimation(t.Context(), "42", channel.Attachment{}, "", "", "")
			return err
		}()},
		{"bad_replyto_photo", chRec.SendPhotoOptions(t.Context(), "42", channel.Attachment{Data: []byte("x")}, channel.PhotoOptions{ReplyTo: "bad"})},
		{"bad_replyto_doc", chRec.SendDocumentOptions(t.Context(), "42", channel.Attachment{Data: []byte("x")}, channel.DocumentOptions{ReplyTo: "bad"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if !errors.Is(tc.err, channel.ErrRefused) {
				t.Errorf("%s = %v; want ErrRefused", tc.name, tc.err)
			}
		})
	}
	if len(rec.Calls()) != 0 {
		t.Fatalf("validation errors made HTTP calls: %+v", rec.Calls())
	}

	// HTTP 400/403 -> ErrRefused; 429/500 -> transient (not ErrRefused); Edit message not modified -> nil.
	for _, tc := range []struct {
		name    string
		status  int
		desc    string
		wantNil bool
		refused bool
	}{
		{"400", http.StatusBadRequest, "Bad Request: wrong", false, true},
		{"403", http.StatusForbidden, "Forbidden: blocked", false, true},
		{"429", http.StatusTooManyRequests, "Too Many Requests", false, false},
		{"500", http.StatusInternalServerError, "Internal", false, false},
		{"not_modified", http.StatusBadRequest, "Bad Request: message is not modified", true, false},
	} {
		t.Run("http_"+tc.name, func(t *testing.T) {
			t.Parallel()
			ch, _ := recording(t, func(string) (int, string) {
				return tc.status, fmt.Sprintf(`{"ok":false,"error_code":%d,"description":%q}`, tc.status, tc.desc)
			})
			err := ch.Edit(t.Context(), "42", "10", "same")
			if tc.wantNil {
				if err != nil {
					t.Errorf("Edit = %v; want nil", err)
				}
				return
			}
			if err == nil || errors.Is(err, channel.ErrRefused) != tc.refused {
				t.Errorf("Edit = %v; want ErrRefused=%t", err, tc.refused)
			}
		})
	}
}

// Pipeline: Telegram delivers reply quote context, user reaction, and choice press
func TestPipelineTelegramDeliversReplyQuoteContextUserReactionAndChoicePress(t *testing.T) {
	t.Parallel()
	replyMsg := telego.Update{
		UpdateID: 1,
		Message: &telego.Message{
			MessageID: 50,
			Date:      1,
			Text:      "Yes, do that",
			From:      &telego.User{ID: sender, FirstName: "Owner", LastName: "User"},
			Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			ReplyToMessage: &telego.Message{
				MessageID: 49,
				Date:      1,
				Caption:   "Old caption",
				From:      &telego.User{ID: 1, IsBot: true, FirstName: "Duq"},
				Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			},
			Quote:         &telego.TextQuote{Text: "caption"},
			ForwardOrigin: &telego.MessageOriginHiddenUser{Type: "hidden_user", Date: 1, SenderUserName: "Alice"},
		},
	}
	fwdChannelMsg := telego.Update{
		UpdateID: 2,
		Message: &telego.Message{
			MessageID:     51,
			Date:          1,
			Text:          "Forwarded post",
			From:          &telego.User{ID: sender, Username: "owner"},
			Chat:          telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			ForwardOrigin: &telego.MessageOriginChannel{Type: "channel", Date: 1, Chat: telego.Chat{ID: -1001, Title: "News"}},
		},
	}
	reactSet := telego.Update{
		UpdateID: 3,
		MessageReaction: &telego.MessageReactionUpdated{
			Chat:        telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			MessageID:   50,
			User:        &telego.User{ID: sender, FirstName: "Owner", LanguageCode: "en"},
			Date:        1,
			NewReaction: []telego.ReactionType{&telego.ReactionTypeEmoji{Type: telego.ReactionEmoji, Emoji: "❤️"}},
		},
	}
	reactClear := telego.Update{
		UpdateID: 4,
		MessageReaction: &telego.MessageReactionUpdated{
			Chat:        telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			MessageID:   50,
			User:        &telego.User{ID: sender, FirstName: "Owner"},
			Date:        2,
			NewReaction: nil,
		},
	}
	reactMulti := telego.Update{
		UpdateID: 5,
		MessageReaction: &telego.MessageReactionUpdated{
			Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			MessageID: 50,
			User:      &telego.User{ID: sender, FirstName: "Owner"},
			Date:      3,
			NewReaction: []telego.ReactionType{
				&telego.ReactionTypeEmoji{Type: telego.ReactionEmoji, Emoji: "🔥"},
				&telego.ReactionTypeCustomEmoji{Type: telego.ReactionCustomEmoji, CustomEmojiID: "999"},
				&telego.ReactionTypePaid{Type: telego.ReactionPaid},
			},
		},
	}
	reactGroup := telego.Update{
		UpdateID: 6,
		MessageReaction: &telego.MessageReactionUpdated{
			Chat:        telego.Chat{ID: -99, Type: telego.ChatTypeGroup, Title: "Team"},
			MessageID:   50,
			User:        &telego.User{ID: sender},
			NewReaction: []telego.ReactionType{&telego.ReactionTypeEmoji{Type: telego.ReactionEmoji, Emoji: "👍"}},
		},
	}
	reactIgnoredChannel := telego.Update{
		UpdateID: 7,
		MessageReaction: &telego.MessageReactionUpdated{
			Chat:        telego.Chat{ID: -1001, Type: telego.ChatTypeChannel},
			MessageID:   50,
			User:        &telego.User{ID: sender},
			NewReaction: []telego.ReactionType{&telego.ReactionTypeEmoji{Type: telego.ReactionEmoji, Emoji: "👍"}},
		},
	}
	sayPress := press("say:Tell me more")

	r := receive(t, nil, nil, replyMsg, fwdChannelMsg, reactSet, reactClear, reactMulti, reactGroup, reactIgnoredChannel, sayPress)
	if !errors.Is(r.err, context.Canceled) {
		t.Fatalf("Receive = %v; want context.Canceled", r.err)
	}
	if len(r.accepted) != 7 {
		t.Fatalf("accepted %d updates; want 7: %+v", len(r.accepted), r.accepted)
	}
	wantReply := &channel.ReplyInfo{
		MessageID:     "49",
		Sender:        "Duq",
		Text:          "Old caption",
		Quote:         "caption",
		ForwardedFrom: "Alice",
	}
	if r.accepted[0].MessageID != "50" || !reflect.DeepEqual(r.accepted[0].Reply, wantReply) {
		t.Errorf("msg 0 = %+v (Reply=%+v); want MessageID=50 Reply=%+v", r.accepted[0], r.accepted[0].Reply, wantReply)
	}
	if r.accepted[1].Reply == nil || r.accepted[1].Reply.ForwardedFrom != "News" {
		t.Errorf("msg 1 Reply = %+v; want ForwardedFrom=News", r.accepted[1].Reply)
	}
	wantReactSet := channel.Inbound{
		ID:         "react:4242:50:3",
		Sender:     "4242",
		SenderName: "Owner",
		Address:    "4242",
		MessageID:  "50",
		Language:   "en",
		Reaction:   &channel.ReactionInfo{MessageID: "50", Emoji: "❤️"},
		ChatKind:   "private",
		Addressed:  true,
	}
	if !reflect.DeepEqual(r.accepted[2], wantReactSet) {
		t.Errorf("reactSet = %+v; want %+v", r.accepted[2], wantReactSet)
	}
	if r.accepted[3].Reaction == nil || r.accepted[3].Reaction.Emoji != "" {
		t.Errorf("reactClear = %+v; want empty Emoji", r.accepted[3].Reaction)
	}
	if r.accepted[4].Reaction == nil || r.accepted[4].Reaction.Emoji != "🔥 custom:999 paid" {
		t.Errorf("reactMulti = %+v; want multi/custom/paid reaction", r.accepted[4].Reaction)
	}
	if r.accepted[5].ChatKind != "group" || r.accepted[5].ChatTitle != "Team" || r.accepted[5].Addressed {
		t.Errorf("reactGroup = %+v; want ChatKind=group ChatTitle=Team Addressed=false", r.accepted[5])
	}
	if r.accepted[6].Press != (channel.ChoicePress{ID: "say:Tell me more"}) {
		t.Errorf("sayPress = %+v; want ChoicePress{ID: say:Tell me more}", r.accepted[6].Press)
	}
}

// Pipeline: Static and animated stickers and GIFs become multimodal turn inputs
func TestPipelineStaticAndAnimatedStickersAndGIFsBecomeMultimodalTurnInputs(t *testing.T) {
	t.Parallel()
	polls := 0
	ch := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/getUpdates"):
			polls++
			if polls == 1 {
				body := `{"ok":true,"result":[` +
					`{"update_id":1,"message":{"message_id":10,"from":{"id":4242,"first_name":"Owner"},"chat":{"id":4242,"type":"private"},"date":1,"sticker":{"file_id":"stk-static","file_unique_id":"u1","type":"regular","width":512,"height":512,"emoji":"🦆","set_name":"duq_pack","file_size":4}}},` +
					`{"update_id":2,"message":{"message_id":11,"from":{"id":4242,"first_name":"Owner"},"chat":{"id":4242,"type":"private"},"date":2,"sticker":{"file_id":"stk-anim","file_unique_id":"u2","type":"regular","width":512,"height":512,"is_animated":true,"emoji":"🎉","set_name":"anim_pack","thumbnail":{"file_id":"stk-thumb","file_unique_id":"tu2","width":128,"height":128,"file_size":3}}}},` +
					`{"update_id":3,"message":{"message_id":12,"from":{"id":4242,"first_name":"Owner"},"chat":{"id":4242,"type":"private"},"date":3,"animation":{"file_id":"gif-1","file_unique_id":"ga1","width":320,"height":240,"duration":2,"mime_type":"image/gif","file_name":"hi.gif","file_size":6}}},` +
					`{"update_id":4,"message":{"message_id":13,"from":{"id":4242,"first_name":"Owner"},"chat":{"id":4242,"type":"private"},"date":4,"animation":{"file_id":"mp4-1","file_unique_id":"ga2","width":320,"height":240,"duration":2,"mime_type":"video/mp4","file_name":"clip.mp4","file_size":999999999,"thumbnail":{"file_id":"anim-thumb","file_unique_id":"ta2","width":128,"height":128,"file_size":3}}}},` +
					`{"update_id":5,"message":{"message_id":14,"from":{"id":4242,"first_name":"Owner"},"chat":{"id":4242,"type":"private"},"date":5,"sticker":{"file_id":"stk-video","file_unique_id":"u4","type":"regular","width":512,"height":512,"is_video":true,"emoji":"🎬","set_name":"vid_pack","thumbnail":{"file_id":"vid-thumb","file_unique_id":"tv4","width":128,"height":128,"file_size":4}}}},` +
					`{"update_id":6,"message":{"message_id":15,"from":{"id":4242,"first_name":"Owner"},"chat":{"id":4242,"type":"private"},"date":6,"sticker":{"file_id":"stk-huge","file_unique_id":"u3","type":"regular","width":512,"height":512,"emoji":"🐘","set_name":"huge_pack","file_size":999999999}}}` +
					`]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			<-req.Context().Done()
			return nil, req.Context().Err()
		case strings.HasSuffix(req.URL.Path, "/getFile"):
			b, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			s := string(b)
			switch {
			case strings.Contains(s, "stk-static"):
				return jsonResp(`{"ok":true,"result":{"file_id":"stk-static","file_path":"stickers/s.webp","file_size":4}}`), nil
			case strings.Contains(s, "stk-thumb"):
				return jsonResp(`{"ok":true,"result":{"file_id":"stk-thumb","file_path":"thumbnails/t.jpg","file_size":3}}`), nil
			case strings.Contains(s, "gif-1"):
				return jsonResp(`{"ok":true,"result":{"file_id":"gif-1","file_path":"animations/hi.gif","file_size":6}}`), nil
			case strings.Contains(s, "anim-thumb"):
				return jsonResp(`{"ok":true,"result":{"file_id":"anim-thumb","file_path":"thumbnails/a.jpg","file_size":3}}`), nil
			case strings.Contains(s, "vid-thumb"):
				return jsonResp(`{"ok":true,"result":{"file_id":"vid-thumb","file_path":"thumbnails/v.webp","file_size":4}}`), nil
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
		case strings.HasSuffix(req.URL.Path, "/stickers/s.webp"):
			return binResp([]byte("WEBP")), nil
		case strings.HasSuffix(req.URL.Path, "/thumbnails/t.jpg"):
			return binResp([]byte("JPG")), nil
		case strings.HasSuffix(req.URL.Path, "/animations/hi.gif"):
			return binResp([]byte("GIF89a")), nil
		case strings.HasSuffix(req.URL.Path, "/thumbnails/a.jpg"):
			return binResp([]byte("AJG")), nil
		case strings.HasSuffix(req.URL.Path, "/thumbnails/v.webp"):
			return binResp([]byte("VWBP")), nil
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
		}
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var got []channel.Inbound
	err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = append(got, in)
		if len(got) == 6 {
			cancel()
		}
		return nil
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive() = %v", err)
	}
	if len(got) != 6 {
		t.Fatalf("got %d messages; want 6", len(got))
	}
	if !strings.Contains(got[0].MediaMeta, "duq_pack") || len(got[0].Attachments) != 1 ||
		got[0].Attachments[0].Name != "sticker.webp" || got[0].Attachments[0].MimeType != "image/webp" {
		t.Errorf("static sticker = %+v", got[0])
	}
	if !strings.Contains(got[1].MediaMeta, "animated=true") || len(got[1].Attachments) != 1 ||
		got[1].Attachments[0].Name != "sticker_thumb.jpg" || got[1].Attachments[0].MimeType != "image/jpeg" {
		t.Errorf("animated sticker thumb = %+v", got[1])
	}
	if !strings.Contains(got[2].MediaMeta, "gif-1") || len(got[2].Attachments) != 1 ||
		got[2].Attachments[0].Name != "animation.gif" || got[2].Attachments[0].MimeType != "image/gif" {
		t.Errorf("gif animation = %+v", got[2])
	}
	if !strings.Contains(got[3].MediaMeta, "mp4-1") || len(got[3].Attachments) != 1 ||
		got[3].Attachments[0].Name != "animation_thumb.jpg" || got[3].Attachments[0].MimeType != "image/jpeg" {
		t.Errorf("mp4 animation thumb = %+v", got[3])
	}
	if !strings.Contains(got[4].MediaMeta, "video=true") || len(got[4].Attachments) != 1 ||
		got[4].Attachments[0].Name != "sticker_thumb.webp" || got[4].Attachments[0].MimeType != "image/webp" {
		t.Errorf("video sticker thumb = %+v", got[4])
	}
	if !strings.Contains(got[5].MediaMeta, "stk-huge") || got[5].AttachmentError == "" || len(got[5].Attachments) != 0 {
		t.Errorf("oversized sticker = %+v; want MediaMeta and AttachmentError", got[5])
	}
	// Ensure message_id is populated cleanly.
	if got[0].MessageID != strconv.Itoa(10) {
		t.Errorf("MessageID = %q; want 10", got[0].MessageID)
	}
}

func jsonResp(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func binResp(data []byte) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}
}

func TestSendReplyQuoteRetryCascade(t *testing.T) {
	t.Parallel()

	t.Run("quote_rich_texts_fallback", func(t *testing.T) {
		t.Parallel()
		attempt := 0
		c, r := recording(t, func(method string) (int, string) {
			if method != "sendRichMessage" {
				return http.StatusOK, acknowledged
			}
			attempt++
			if attempt == 1 {
				return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: QUOTE_TEXT_INVALID"}`
			}
			return http.StatusOK, `{"ok":true,"result":{"message_id":101,"date":1,"chat":{"id":4242,"type":"private"}}}`
		})

		msgID, err := c.SendReply(t.Context(), "4242", channel.Reply{
			Text:    "Noted",
			ReplyTo: "77",
			Quote:   "exact quote",
			Choices: []channel.Choice{{Label: "OK"}},
		})
		if err != nil || msgID != "101" {
			t.Fatalf("SendReply = %q, %v; want 101, nil", msgID, err)
		}
		calls := r.Calls()
		if len(calls) != 2 {
			t.Fatalf("got %d calls; want 2", len(calls))
		}
		if got, want := calls[0].body["reply_parameters"], decoded(t, `{"message_id":77,"quote":"exact quote","allow_sending_without_reply":true}`); !reflect.DeepEqual(got, want) {
			t.Errorf("call[0] reply_parameters = %+v; want %+v", got, want)
		}
		if got, want := calls[1].body["reply_parameters"], decoded(t, `{"message_id":77,"quote_rich_texts":["exact quote"],"allow_sending_without_reply":true}`); !reflect.DeepEqual(got, want) {
			t.Errorf("call[1] reply_parameters = %+v; want %+v", got, want)
		}
		if calls[1].body["reply_markup"] == nil {
			t.Errorf("call[1] missing reply_markup: %+v", calls[1].body)
		}
	})

	t.Run("strip_quote_fallback", func(t *testing.T) {
		t.Parallel()
		attempt := 0
		c, r := recording(t, func(method string) (int, string) {
			if method != "sendRichMessage" {
				return http.StatusOK, acknowledged
			}
			attempt++
			if attempt <= 2 {
				return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: QUOTE_TEXT_INVALID"}`
			}
			return http.StatusOK, `{"ok":true,"result":{"message_id":102,"date":1,"chat":{"id":4242,"type":"private"}}}`
		})

		msgID, err := c.SendReply(t.Context(), "4242", channel.Reply{
			Text:    "Anchored reply",
			ReplyTo: "77",
			Quote:   "crosses entities",
			Choices: []channel.Choice{{Label: "Done"}},
		})
		if err != nil || msgID != "102" {
			t.Fatalf("SendReply = %q, %v; want 102, nil", msgID, err)
		}
		calls := r.Calls()
		if len(calls) != 3 {
			t.Fatalf("got %d calls; want 3", len(calls))
		}
		if got, want := calls[2].body["reply_parameters"], decoded(t, `{"message_id":77,"allow_sending_without_reply":true}`); !reflect.DeepEqual(got, want) {
			t.Errorf("call[2] reply_parameters = %+v; want %+v", got, want)
		}
		if calls[2].body["reply_markup"] == nil {
			t.Errorf("call[2] missing reply_markup: %+v", calls[2].body)
		}
	})

	t.Run("non_quote_400_no_retry", func(t *testing.T) {
		t.Parallel()
		c, r := recording(t, func(string) (int, string) {
			return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
		})

		_, err := c.SendReply(t.Context(), "4242", channel.Reply{
			Text:    "Hi",
			ReplyTo: "77",
			Quote:   "exact quote",
		})
		if !errors.Is(err, channel.ErrRefused) {
			t.Fatalf("SendReply = %v; want ErrRefused", err)
		}
		if calls := r.Calls(); len(calls) != 1 {
			t.Fatalf("got %d calls; want 1", len(calls))
		}
	})
}

func TestReceiveInboundRichMessageAndQuoteRichTexts(t *testing.T) {
	t.Parallel()

	polls := 0
	ch := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/getUpdates") {
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
		}
		polls++
		if polls == 1 {
			body := `{"ok":true,"result":[` +
				`{"update_id":1,"message":{` +
				`"message_id":60,"date":1,"text":"Look at this",` +
				`"from":{"id":4242,"is_bot":false,"first_name":"Owner"},` +
				`"chat":{"id":4242,"type":"private"},` +
				`"reply_to_message":{` +
				`"message_id":59,"date":1,` +
				`"from":{"id":1,"is_bot":true,"first_name":"Duq"},` +
				`"chat":{"id":4242,"type":"private"},` +
				`"rich_message":{"blocks":[` +
				`{"type":"paragraph","text":["Hello ",{"type":"bold","text":"bold"}," ",{"type":"spoiler","text":"secret"}," ",{"type":"code","text":"fmt.Println()"}]},` +
				`{"type":"expandable_blockquote","blocks":[{"type":"paragraph","text":"Quoted line"}],"credit":"Source"},` +
				`{"type":"details","summary":"More","blocks":[{"type":"paragraph","text":"Hidden detail"}]},` +
				`{"type":"list","items":[{"label":"•","blocks":[{"type":"paragraph","text":"Item A"}]},{"label":"2.","blocks":[{"type":"paragraph","text":"Item B"}]}]},` +
				`{"type":"table","cells":[[{"text":"Col A","align":"left","valign":"top"},{"text":"Col B","align":"left","valign":"top"}]]}` +
				`]}` +
				`},` +
				`"quote":{"text":"","rich_texts":["first part",[{"type":"bold","text":"second"}," span"]],"position":0,"is_manual":true}` +
				`}},` +
				`{"update_id":2,"message":{` +
				`"message_id":61,"date":2,` +
				`"from":{"id":4242,"is_bot":false,"first_name":"Owner"},` +
				`"chat":{"id":4242,"type":"private"},` +
				`"rich_message":{"blocks":[` +
				`{"type":"heading","size":2,"text":"Status"},` +
				`{"type":"paragraph","text":[{"type":"url","text":"Docs","url":"https://example.com"},{"type":"custom_emoji","custom_emoji_id":"e1","alternative_text":"🦆"}]}` +
				`]}` +
				`}}` +
				`]}`
			return jsonResp(body), nil
		}
		<-req.Context().Done()
		return nil, req.Context().Err()
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var got []channel.Inbound
	err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = append(got, in)
		if len(got) == 2 {
			cancel()
		}
		return nil
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive() = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d messages; want 2", len(got))
	}
	wantReplyText := strings.Join([]string{
		"Hello bold secret fmt.Println()",
		"Quoted line",
		"Source",
		"More",
		"Hidden detail",
		"• Item A",
		"2. Item B",
		"Col A | Col B",
	}, "\n")
	if got[0].Reply == nil {
		t.Fatalf("got[0].Reply = nil; want populated ReplyInfo")
	}
	if got[0].Reply.Text != wantReplyText {
		t.Errorf("Reply.Text = %q; want %q", got[0].Reply.Text, wantReplyText)
	}
	if wantQuote := "first part\nsecond span"; got[0].Reply.Quote != wantQuote {
		t.Errorf("Reply.Quote = %q; want %q", got[0].Reply.Quote, wantQuote)
	}
	if wantText := "Status\nDocs🦆"; got[1].Text != wantText {
		t.Errorf("got[1].Text = %q; want %q", got[1].Text, wantText)
	}
}

func TestFormatRichMarkdownExpandableBlockquote(t *testing.T) {
	t.Parallel()

	input := strings.Join([]string{
		"Intro line",
		"Second line",
		"<blockquote expandable>",
		"Line 1",
		"Line 2",
		"Line 3",
		"</blockquote>",
		"```html",
		"<blockquote expandable>",
		"Code A",
		"Code B",
		"</blockquote>",
		"```",
		"<details><summary>More</summary>",
		"",
		"**Bold** body",
		"</details>",
		"Outro",
	}, "\n")

	wantMarkdown := strings.Join([]string{
		"Intro line  ",
		"Second line  ",
		"<blockquote expandable>Line 1<br>Line 2<br>Line 3</blockquote>  ",
		"```html",
		"<blockquote expandable>",
		"Code A",
		"Code B",
		"</blockquote>",
		"```",
		"<details><summary>More</summary>",
		"",
		"**Bold** body  ",
		"</details>  ",
		"Outro",
	}, "\n")

	c, r := recording(t, sentMessages())
	if _, err := c.Send(t.Context(), "4242", input, 0); err != nil {
		t.Fatalf("Send = %v", err)
	}
	if _, err := c.SendReply(t.Context(), "4242", channel.Reply{Text: input}); err != nil {
		t.Fatalf("SendReply = %v", err)
	}
	if err := c.Edit(t.Context(), "4242", "88", input); err != nil {
		t.Fatalf("Edit = %v", err)
	}

	calls := r.Calls()
	if len(calls) != 3 {
		t.Fatalf("got %d calls; want 3", len(calls))
	}
	for i, call := range calls {
		rm, ok := call.body["rich_message"].(map[string]any)
		if !ok {
			t.Fatalf("call[%d] missing rich_message: %+v", i, call.body)
		}
		if rm["markdown"] != wantMarkdown {
			t.Errorf("call[%d] markdown =\n%q\nwant:\n%q", i, rm["markdown"], wantMarkdown)
		}
	}
}

func TestFormatRichMarkdownEdgeCases(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{
			name: "inline_two_on_one_line",
			in:   "<blockquote expandable>A</blockquote> mid <blockquote expandable>B\nC</blockquote>",
			want: "<blockquote expandable>A</blockquote> mid <blockquote expandable>B<br>C</blockquote>",
		},
		{
			name: "blank_internal_line",
			in:   "<blockquote expandable>\nLine 1\n\nLine 2\n</blockquote>",
			want: "<blockquote expandable>Line 1<br><br>Line 2</blockquote>",
		},
		{
			name: "empty_block",
			in:   "<blockquote expandable>\n</blockquote>",
			want: "<blockquote expandable></blockquote>",
		},
		{
			name: "unclosed_block_untouched",
			in:   "<blockquote expandable>\nLine 1\nLine 2",
			want: "<blockquote expandable>\nLine 1\nLine 2",
		},
		{
			name: "inline_backtick_untouched",
			in:   "Use `<blockquote expandable>a\nb</blockquote>` here",
			want: "Use `<blockquote expandable>a\nb</blockquote>` here",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := formatRichMarkdown(tc.in); got != tc.want {
				t.Errorf("formatRichMarkdown = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestRichMessageTextAllBlocksAndInlineTypes(t *testing.T) {
	t.Parallel()
	p := func(s string) *telego.RichTextPlain {
		v := telego.RichTextPlain(s)
		return &v
	}
	msg := &telego.RichMessage{
		Blocks: []telego.RichBlock{
			&telego.RichBlockPreformatted{Text: p("code block")},
			&telego.RichBlockFooter{Text: p("foot")},
			&telego.RichBlockThinking{Text: p("thinking")},
			&telego.RichBlockMathematicalExpression{Expression: "x^2"},
			&telego.RichBlockDivider{},
			&telego.RichBlockAnchor{Name: "top"},
			&telego.RichBlockButtons{Buttons: []telego.RichMessageButton{{Text: p("Ignore")}}},
			&telego.RichBlockBlockQuotation{
				Blocks: []telego.RichBlock{&telego.RichBlockParagraph{Text: p("bq")}},
				Credit: p("author"),
			},
			&telego.RichBlockPullQuotation{Text: p("pull"), Credit: p("src")},
			&telego.RichBlockCollage{
				Blocks:  []telego.RichBlock{&telego.RichBlockPhoto{Caption: &telego.RichBlockCaption{Text: p("pic"), Credit: p("cam")}}},
				Caption: &telego.RichBlockCaption{Text: p("album")},
			},
			&telego.RichBlockSlideshow{
				Blocks: []telego.RichBlock{&telego.RichBlockVideo{Caption: &telego.RichBlockCaption{Text: p("vid")}}},
			},
			&telego.RichBlockAudio{Caption: &telego.RichBlockCaption{Text: p("aud")}},
			&telego.RichBlockDocument{Caption: &telego.RichBlockCaption{Text: p("doc")}},
			&telego.RichBlockAnimation{Caption: &telego.RichBlockCaption{Text: p("gif")}},
			&telego.RichBlockVoiceNote{Caption: &telego.RichBlockCaption{Text: p("vn")}},
			&telego.RichBlockMap{Caption: &telego.RichBlockCaption{Text: p("map")}},
			&telego.RichBlockParagraph{
				Text: &telego.RichTextList{
					&telego.RichTextItalic{Text: p("i")},
					&telego.RichTextUnderline{Text: p("u")},
					&telego.RichTextStrikethrough{Text: p("s")},
					&telego.RichTextSubscript{Text: p("sub")},
					&telego.RichTextSuperscript{Text: p("sup")},
					&telego.RichTextMarked{Text: p("m")},
					&telego.RichTextDateTime{Text: p("dt")},
					&telego.RichTextTextMention{Text: p("tm")},
					&telego.RichTextEmailAddress{Text: p("e@x")},
					&telego.RichTextPhoneNumber{Text: p("123")},
					&telego.RichTextBankCardNumber{Text: p("4111")},
					&telego.RichTextTonAddress{Text: p("EQ")},
					&telego.RichTextMention{Text: p("@u")},
					&telego.RichTextHashtag{Text: p("#h")},
					&telego.RichTextCashtag{Text: p("$c")},
					&telego.RichTextBotCommand{Text: p("/cmd")},
					&telego.RichTextAnchorLink{Text: p("top")},
					&telego.RichTextReference{Text: p("ref")},
					&telego.RichTextReferenceLink{Text: p("rlink")},
					&telego.RichTextMathematicalExpression{Expression: "y"},
					&telego.RichTextButton{Button: telego.RichMessageButton{Text: p("btn")}},
					&telego.RichTextAnchor{Name: "a"},
				},
			},
		},
	}
	want := strings.Join([]string{
		"code block",
		"foot",
		"thinking",
		"x^2",
		"bq",
		"author",
		"pull",
		"src",
		"pic",
		"cam",
		"album",
		"vid",
		"aud",
		"doc",
		"gif",
		"vn",
		"map",
		"iussubsupmdttme@x1234111EQ@u#h$c/cmdtoprefrlinkybtn",
	}, "\n")
	if got := richMessageText(msg); got != want {
		t.Errorf("richMessageText =\n%q\nwant:\n%q", got, want)
	}
	if got := richMessageText(nil); got != "" {
		t.Errorf("richMessageText(nil) = %q; want empty", got)
	}
}
