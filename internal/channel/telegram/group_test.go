package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"testing"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestTelegramParseChatAddressAndLeaveChat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		addr       string
		wantChatID int64
		wantThread int
		wantErr    bool
	}{
		{name: "private_chat", addr: "4242", wantChatID: 4242},
		{name: "group_chat", addr: "-100123456", wantChatID: -100123456},
		{name: "forum_topic", addr: "-100123456/topic/9", wantChatID: -100123456, wantThread: 9},
		{name: "empty", addr: "", wantErr: true},
		{name: "non_numeric", addr: "abc", wantErr: true},
		{name: "zero_topic", addr: "-1001/topic/0", wantErr: true},
		{name: "negative_topic", addr: "-1001/topic/-3", wantErr: true},
		{name: "non_numeric_topic", addr: "-1001/topic/abc", wantErr: true},
		{name: "empty_topic", addr: "-1001/topic/", wantErr: true},
		{name: "bad_chat_with_topic", addr: "abc/topic/9", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			chatID, threadID, err := parseChatAddress(tc.addr)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseChatAddress(%q) err = %v; wantErr=%t", tc.addr, err, tc.wantErr)
			}
			if !tc.wantErr && (chatID != tc.wantChatID || threadID != tc.wantThread) {
				t.Errorf("parseChatAddress(%q) = (%d, %d); want (%d, %d)", tc.addr, chatID, threadID, tc.wantChatID, tc.wantThread)
			}
		})
	}

	c, r := recording(t, func(string) (int, string) { return http.StatusOK, acknowledged })
	if err := c.LeaveChat(t.Context(), "-10099/topic/7"); err != nil {
		t.Fatalf("LeaveChat = %v; want nil", err)
	}
	calls := r.Calls()
	if len(calls) != 1 || calls[0].method != "leaveChat" {
		t.Fatalf("calls = %+v; want 1 leaveChat", calls)
	}
	if calls[0].body["chat_id"] != float64(-10099) || calls[0].body["message_thread_id"] != nil {
		t.Errorf("leaveChat body = %+v; want chat_id=-10099 without message_thread_id", calls[0].body)
	}

	cInvalid, rInvalid := recording(t, sentMessages())
	if err := cInvalid.LeaveChat(t.Context(), "-10099/topic/0"); !errors.Is(err, channel.ErrRefused) || len(rInvalid.Calls()) != 0 {
		t.Errorf("LeaveChat(invalid) = %v, calls=%+v; want ErrRefused and 0 calls", err, rInvalid.Calls())
	}

	for _, tc := range []struct {
		name    string
		status  int
		refused bool
	}{
		{name: "400", status: http.StatusBadRequest, refused: true},
		{name: "403", status: http.StatusForbidden, refused: true},
		{name: "429", status: http.StatusTooManyRequests, refused: false},
		{name: "500", status: http.StatusInternalServerError, refused: false},
	} {
		t.Run("leave_http_"+tc.name, func(t *testing.T) {
			t.Parallel()
			ch, _ := recording(t, func(string) (int, string) {
				return tc.status, fmt.Sprintf(`{"ok":false,"error_code":%d,"description":"err"}`, tc.status)
			})
			err := ch.LeaveChat(t.Context(), "-10099")
			if err == nil || errors.Is(err, channel.ErrRefused) != tc.refused {
				t.Errorf("LeaveChat(%d) = %v; want ErrRefused=%t", tc.status, err, tc.refused)
			}
		})
	}
}

func TestTelegramTopicAddressRoutesMessageThreadIDOnOutboundSends(t *testing.T) {
	t.Parallel()
	const topicAddr = "-100123/topic/9"
	c, r := recording(t, func(method string) (int, string) {
		switch method {
		case "sendRichMessage", "sendPoll", "sendSticker", "sendAnimation", "sendPhoto", "sendDocument", "sendVoice":
			return http.StatusOK, `{"ok":true,"result":{"message_id":301,"date":1,"chat":{"id":-100123,"type":"supergroup"}}}`
		case "editMessageText":
			return http.StatusOK, `{"ok":true,"result":{"message_id":50,"date":1,"chat":{"id":-100123,"type":"supergroup"}}}`
		default:
			return http.StatusOK, acknowledged
		}
	})

	if _, err := c.Send(t.Context(), topicAddr, "Hello topic", 0); err != nil {
		t.Fatalf("Send = %v", err)
	}
	if err := c.SendChoices(t.Context(), topicAddr, "Pick", []channel.Choice{{ID: "a", Label: "A"}}); err != nil {
		t.Fatalf("SendChoices = %v", err)
	}
	if _, err := c.SendApproval(t.Context(), topicAddr, channel.ApprovalCard{ID: "1-1", Tool: "bash"}); err != nil {
		t.Fatalf("SendApproval = %v", err)
	}
	if _, err := c.SendReply(t.Context(), topicAddr, channel.Reply{Text: "Reply", ReplyTo: "50"}); err != nil {
		t.Fatalf("SendReply = %v", err)
	}
	if err := c.SendPhotoOptions(t.Context(), topicAddr, channel.Attachment{Name: "p.png", Data: []byte("png")}, channel.PhotoOptions{Caption: "pic"}); err != nil {
		t.Fatalf("SendPhotoOptions = %v", err)
	}
	if err := c.SendDocumentOptions(t.Context(), topicAddr, channel.Attachment{Name: "d.txt", Data: []byte("txt")}, channel.DocumentOptions{Caption: "doc"}); err != nil {
		t.Fatalf("SendDocumentOptions = %v", err)
	}
	if err := c.SendVoice(t.Context(), topicAddr, []byte("OggS")); err != nil {
		t.Fatalf("SendVoice = %v", err)
	}
	if _, err := c.SendSticker(t.Context(), topicAddr, "stk-1", ""); err != nil {
		t.Fatalf("SendSticker = %v", err)
	}
	if _, err := c.SendAnimation(t.Context(), topicAddr, channel.Attachment{}, "anim-1", "cap", ""); err != nil {
		t.Fatalf("SendAnimation = %v", err)
	}
	if _, err := c.SendPoll(t.Context(), topicAddr, channel.Poll{Question: "Q?", Options: []string{"A", "B"}}); err != nil {
		t.Fatalf("SendPoll = %v", err)
	}
	if err := c.SendAction(t.Context(), topicAddr, "typing"); err != nil {
		t.Fatalf("SendAction = %v", err)
	}
	c.Draft(t.Context(), topicAddr, 7, channel.Draft{Text: "Hi"})
	h, err := c.StartProgress(t.Context(), topicAddr, "Sync")
	if err != nil {
		t.Fatalf("StartProgress = %v", err)
	}
	if err := h.Done(t.Context(), "ok"); err != nil {
		t.Fatalf("Progress Done = %v", err)
	}
	if err := c.Edit(t.Context(), topicAddr, "50", "Edited"); err != nil {
		t.Fatalf("Edit = %v", err)
	}
	if err := c.Pin(t.Context(), topicAddr, "50", false); err != nil {
		t.Fatalf("Pin = %v", err)
	}
	if err := c.React(t.Context(), topicAddr, "50", "👍"); err != nil {
		t.Fatalf("React = %v", err)
	}
	if err := c.ResolveApproval(t.Context(), topicAddr, "50"); err != nil {
		t.Fatalf("ResolveApproval = %v", err)
	}

	threadRequired := map[string]bool{
		"sendRichMessage":      true,
		"sendPhoto":            true,
		"sendDocument":         true,
		"sendVoice":            true,
		"sendSticker":          true,
		"sendAnimation":        true,
		"sendPoll":             true,
		"sendChatAction":       true,
		"sendRichMessageDraft": true,
	}
	threadForbidden := map[string]bool{
		"editMessageText":        true,
		"pinChatMessage":         true,
		"unpinChatMessage":       true,
		"setMessageReaction":     true,
		"editMessageReplyMarkup": true,
	}
	for i, call := range r.Calls() {
		if gotChat := fmt.Sprint(call.body["chat_id"]); gotChat != "-100123" {
			t.Errorf("call[%d] %s chat_id = %q; want -100123", i, call.method, gotChat)
		}
		threadVal, hasThread := call.body["message_thread_id"]
		switch {
		case threadRequired[call.method]:
			if !hasThread || fmt.Sprint(threadVal) != "9" {
				t.Errorf("call[%d] %s message_thread_id = %v (present=%t); want 9", i, call.method, threadVal, hasThread)
			}
		case threadForbidden[call.method]:
			if hasThread {
				t.Errorf("call[%d] %s unexpectedly sent message_thread_id=%v", i, call.method, threadVal)
			}
		}
	}
}

func TestTelegramMyChatMemberUpdates(t *testing.T) {
	t.Parallel()
	addedMember := telego.Update{
		UpdateID: 1,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: -1001, Type: telego.ChatTypeSupergroup, Title: "Engineering"},
			From: telego.User{ID: 4242, FirstName: "Owner", LastName: "User", Username: "owner"},
			OldChatMember: &telego.ChatMemberLeft{
				Status: telego.MemberStatusLeft,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberMember{
				Status: telego.MemberStatusMember,
				User:   telego.User{ID: 1, IsBot: true},
			},
		},
	}
	promotedAdmin := telego.Update{
		UpdateID: 2,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: -1002, Type: telego.ChatTypeGroup, Title: "Ops"},
			From: telego.User{ID: 99, Username: "alice"},
			OldChatMember: &telego.ChatMemberMember{
				Status: telego.MemberStatusMember,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberAdministrator{
				Status: telego.MemberStatusAdministrator,
				User:   telego.User{ID: 1, IsBot: true},
			},
		},
	}
	restrictedMember := telego.Update{
		UpdateID: 3,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: -1003, Type: telego.ChatTypeSupergroup, Title: "Muted"},
			From: telego.User{ID: 99, FirstName: "Bob"},
			OldChatMember: &telego.ChatMemberMember{
				Status: telego.MemberStatusMember,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberRestricted{
				Status:   telego.MemberStatusRestricted,
				User:     telego.User{ID: 1, IsBot: true},
				IsMember: false,
			},
		},
	}
	kicked := telego.Update{
		UpdateID: 4,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: -1001, Type: telego.ChatTypeSupergroup, Title: "Engineering"},
			From: telego.User{ID: 4242, FirstName: "Owner"},
			OldChatMember: &telego.ChatMemberMember{
				Status: telego.MemberStatusMember,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberBanned{
				Status: telego.MemberStatusBanned,
				User:   telego.User{ID: 1, IsBot: true},
			},
		},
	}
	restrictedActive := telego.Update{
		UpdateID: 5,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: -1004, Type: telego.ChatTypeSupergroup, Title: "ReadOnly"},
			From: telego.User{ID: 4242, FirstName: "Owner"},
			OldChatMember: &telego.ChatMemberLeft{
				Status: telego.MemberStatusLeft,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberRestricted{
				Status:   telego.MemberStatusRestricted,
				User:     telego.User{ID: 1, IsBot: true},
				IsMember: true,
			},
		},
	}
	privateBlocked := telego.Update{
		UpdateID: 6,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
			From: telego.User{ID: 4242, FirstName: "Owner"},
			OldChatMember: &telego.ChatMemberMember{
				Status: telego.MemberStatusMember,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberBanned{
				Status: telego.MemberStatusBanned,
				User:   telego.User{ID: 1, IsBot: true},
			},
		},
	}

	leftToBanned := telego.Update{
		UpdateID: 7,
		MyChatMember: &telego.ChatMemberUpdated{
			Chat: telego.Chat{ID: -1005, Type: telego.ChatTypeSupergroup, Title: "LeftAlready"},
			From: telego.User{ID: 99, Username: "alice"},
			OldChatMember: &telego.ChatMemberLeft{
				Status: telego.MemberStatusLeft,
				User:   telego.User{ID: 1, IsBot: true},
			},
			NewChatMember: &telego.ChatMemberBanned{
				Status: telego.MemberStatusBanned,
				User:   telego.User{ID: 1, IsBot: true},
			},
		},
	}

	r := receive(t, nil, nil, addedMember, promotedAdmin, restrictedMember, kicked, restrictedActive, privateBlocked, leftToBanned)
	if !errors.Is(r.err, context.Canceled) {
		t.Fatalf("Receive = %v; want context.Canceled", r.err)
	}
	want := []channel.Inbound{
		{
			ID:         "member:-1001:1",
			Sender:     "4242",
			SenderName: "Owner User (@owner)",
			Address:    "-1001",
			ChatKind:   "group",
			ChatTitle:  "Engineering",
			Membership: &channel.MembershipChange{Joined: true, AddedBy: "4242", Title: "Engineering"},
		},
		{
			ID:         "member:-1003:3",
			Sender:     "99",
			SenderName: "Bob",
			Address:    "-1003",
			ChatKind:   "group",
			ChatTitle:  "Muted",
			Membership: &channel.MembershipChange{Joined: false, AddedBy: "99", Title: "Muted"},
		},
		{
			ID:         "member:-1001:4",
			Sender:     "4242",
			SenderName: "Owner",
			Address:    "-1001",
			ChatKind:   "group",
			ChatTitle:  "Engineering",
			Membership: &channel.MembershipChange{Joined: false, AddedBy: "4242", Title: "Engineering"},
		},
		{
			ID:         "member:-1004:5",
			Sender:     "4242",
			SenderName: "Owner",
			Address:    "-1004",
			ChatKind:   "group",
			ChatTitle:  "ReadOnly",
			Membership: &channel.MembershipChange{Joined: true, AddedBy: "4242", Title: "ReadOnly"},
		},
	}
	if !reflect.DeepEqual(r.accepted, want) {
		t.Errorf("accepted = %+v;\nwant     = %+v", r.accepted, want)
	}
}

func TestTelegramGroupReceiveLazyGetMeTopicsAndAddressedDetection(t *testing.T) {
	t.Parallel()

	botUser := telego.User{ID: 1, IsBot: true, FirstName: "Duq", Username: "duq_bot"}
	otherUser := telego.User{ID: 77, FirstName: "Alice", LastName: "Smith", Username: "alice"}
	forumChat := telego.Chat{ID: -100500, Type: telego.ChatTypeSupergroup, Title: "Project"}
	topicRoot := &telego.Message{
		MessageID:         9,
		Date:              1,
		From:              &botUser,
		Chat:              forumChat,
		ForumTopicCreated: &telego.ForumTopicCreated{Name: "Deploy"},
	}

	updates := []telego.Update{
		// 1. Plain unaddressed chatter inside a forum topic (ReplyToMessage points to bot's ForumTopicCreated root).
		{UpdateID: 1, Message: &telego.Message{
			MessageID:       10,
			MessageThreadID: 9,
			IsTopicMessage:  true,
			Date:            1,
			Text:            "anyone around?",
			From:            &otherUser,
			Chat:            forumChat,
			ReplyToMessage:  topicRoot,
		}},
		// 2. @DUQ_BOT mention entity inside topic -> Addressed: true.
		{UpdateID: 2, Message: &telego.Message{
			MessageID:       11,
			MessageThreadID: 9,
			IsTopicMessage:  true,
			Date:            2,
			Text:            "hey @DUQ_BOT check status",
			Entities:        []telego.MessageEntity{{Type: telego.EntityTypeMention, Offset: 4, Length: 8}},
			From:            &otherUser,
			Chat:            forumChat,
			ReplyToMessage:  topicRoot,
		}},
		// 3. Lookalike @duq_bot_2 without entity -> Addressed: false.
		{UpdateID: 3, Message: &telego.Message{
			MessageID: 12,
			Date:      3,
			Text:      "ping @duq_bot_2",
			From:      &otherUser,
			Chat:      forumChat,
		}},
		// 4. Bare /help command -> Addressed: true, Command: "help".
		{UpdateID: 4, Message: &telego.Message{
			MessageID: 13,
			Date:      4,
			Text:      "/help topic",
			Entities:  commandEntity(0, 5),
			From:      &otherUser,
			Chat:      forumChat,
		}},
		// 5. /help@duq_bot command -> Addressed: true, Command: "help".
		{UpdateID: 5, Message: &telego.Message{
			MessageID: 14,
			Date:      5,
			Text:      "/help@duq_bot now",
			Entities:  commandEntity(0, 13),
			From:      &otherUser,
			Chat:      forumChat,
		}},
		// 6. /help@other_bot command -> Addressed: false, Command: "".
		{UpdateID: 6, Message: &telego.Message{
			MessageID: 15,
			Date:      6,
			Text:      "/help@other_bot now",
			Entities:  commandEntity(0, 15),
			From:      &otherUser,
			Chat:      forumChat,
		}},
		// 7. Direct reply to a normal bot message -> Addressed: true.
		{UpdateID: 7, Message: &telego.Message{
			MessageID: 16,
			Date:      7,
			Text:      "thanks!",
			From:      &otherUser,
			Chat:      forumChat,
			ReplyToMessage: &telego.Message{
				MessageID: 15,
				Date:      6,
				Text:      "Previous bot answer",
				From:      &botUser,
				Chat:      forumChat,
			},
		}},
		// 8. Message from a bot -> ignored.
		{UpdateID: 8, Message: &telego.Message{
			MessageID: 17,
			Date:      8,
			Text:      "@duq_bot echo",
			From:      &telego.User{ID: 88, IsBot: true, FirstName: "OtherBot"},
			Chat:      forumChat,
		}},
		// 9. Topic callback query -> Address: "-100500/topic/9", ChatKind: "group", Addressed: true.
		{UpdateID: 9, CallbackQuery: &telego.CallbackQuery{
			ID:   "cq-topic",
			From: otherUser,
			Data: "ch:opt:1",
			Message: &telego.Message{
				MessageID:       18,
				MessageThreadID: 9,
				IsTopicMessage:  true,
				Date:            9,
				Chat:            forumChat,
			},
		}},
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	polls := updatesOf(t, updates...)
	var mu sync.Mutex
	asked := 0
	getMeCalls := 0
	c, _ := recording(t, func(method string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		switch method {
		case "getMe":
			getMeCalls++
			return http.StatusOK, bot
		case "answerCallbackQuery":
			return http.StatusOK, acknowledged
		case "getUpdates":
			if asked++; asked == 2 {
				cancel()
			}
			return polls(method)
		default:
			return http.StatusOK, acknowledged
		}
	})

	var got []channel.Inbound
	err := c.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = append(got, in)
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive = %v; want context.Canceled", err)
	}
	if getMeCalls != 1 {
		t.Errorf("getMe called %d times across group updates; want 1", getMeCalls)
	}
	if len(got) != 8 {
		t.Fatalf("accepted %d updates; want 8: %+v", len(got), got)
	}

	// Verify topic addressing, ChatTitle, SenderName, Addressed, and Command.
	if got[0].Address != "-100500/topic/9" || got[0].ChatKind != "group" || got[0].ChatTitle != "Project / Deploy" ||
		got[0].SenderName != "Alice Smith (@alice)" || got[0].Addressed {
		t.Errorf("msg 0 (topic chatter) = %+v", got[0])
	}
	if !got[1].Addressed || got[1].Address != "-100500/topic/9" {
		t.Errorf("msg 1 (topic @DUQ_BOT) = %+v; want Addressed=true in topic 9", got[1])
	}
	if got[2].Addressed || got[2].Address != "-100500" || got[2].ChatTitle != "Project" {
		t.Errorf("msg 2 (lookalike) = %+v; want Addressed=false in -100500", got[2])
	}
	if !got[3].Addressed || got[3].Command != "help" || !reflect.DeepEqual(got[3].Words, []string{"topic"}) {
		t.Errorf("msg 3 (/help) = %+v", got[3])
	}
	if !got[4].Addressed || got[4].Command != "help" || !reflect.DeepEqual(got[4].Words, []string{"now"}) {
		t.Errorf("msg 4 (/help@duq_bot) = %+v", got[4])
	}
	if got[5].Addressed || got[5].Command != "" {
		t.Errorf("msg 5 (/help@other_bot) = %+v; want Addressed=false Command=\"\"", got[5])
	}
	if !got[6].Addressed {
		t.Errorf("msg 6 (reply to bot) = %+v; want Addressed=true", got[6])
	}
	if got[7].Address != "-100500/topic/9" || got[7].ChatKind != "group" || got[7].ChatTitle != "Project" ||
		!got[7].Addressed || got[7].Press != (channel.ChoicePress{ID: "opt:1"}) {
		t.Errorf("msg 7 (topic callback) = %+v", got[7])
	}
}

func TestTelegramPrivateReceiveNeverCallsGetMe(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal([]telego.Update{privateMessage(1, sender, "hello", nil)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	polls := 0
	c, r := recording(t, func(method string) (int, string) {
		if method == "getUpdates" {
			polls++
			if polls == 1 {
				return http.StatusOK, `{"ok":true,"result":` + string(raw) + `}`
			}
			cancel()
			return http.StatusOK, `{"ok":true,"result":[]}`
		}
		t.Fatalf("unexpected Bot API call %q during private Receive", method)
		return http.StatusInternalServerError, ""
	})
	if err := c.Receive(ctx, func(context.Context, channel.Inbound) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive = %v; want context.Canceled", err)
	}
	for _, call := range r.Calls() {
		if call.method == "getMe" {
			t.Errorf("private Receive unexpectedly called getMe")
		}
	}
}
