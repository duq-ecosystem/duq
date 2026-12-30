package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.GroupLeaver = (*Channel)(nil)

// parseChatAddress parses "<chat_id>" or "<chat_id>/topic/<thread_id>" into its chat and optional forum thread IDs.
func parseChatAddress(address string) (chatID int64, threadID int, err error) {
	chatPart, threadPart, hasTopic := strings.Cut(address, "/topic/")
	if !hasTopic {
		chatID, err = strconv.ParseInt(address, 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("address %q is not a chat identifier: %w", address, err)
		}
		return chatID, 0, nil
	}
	chatID, err = strconv.ParseInt(chatPart, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("address %q is not a chat identifier: %w", address, err)
	}
	threadID, err = strconv.Atoi(threadPart)
	if err != nil || threadID <= 0 {
		return 0, 0, fmt.Errorf("address %q has invalid topic thread identifier", address)
	}
	return chatID, threadID, nil
}

// LeaveChat leaves the Telegram group or supergroup identified by address.
func (c *Channel) LeaveChat(ctx context.Context, address string) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	err = c.bot.LeaveChat(ctx, &telego.LeaveChatParams{
		ChatID: tu.ID(chatID),
	})
	if err == nil {
		c.groups.evict(chatID)
	}
	return classifySendErr(err)
}

func isTopicAddress(chat telego.Chat, isTopic bool, threadID int) bool {
	kind := chatKind(chat.Type)
	return (kind == "group" || kind == "private") && isTopic && threadID > 0
}

func inboundAddress(chat telego.Chat, isTopic bool, threadID int) string {
	if isTopicAddress(chat, isTopic, threadID) {
		return fmt.Sprintf("%d/topic/%d", chat.ID, threadID)
	}
	return strconv.FormatInt(chat.ID, 10)
}

func inboundParentAddress(chat telego.Chat, isTopic bool, threadID int) string {
	if isTopicAddress(chat, isTopic, threadID) {
		return strconv.FormatInt(chat.ID, 10)
	}
	return ""
}

func chatKind(chatType string) string {
	switch chatType {
	case telego.ChatTypePrivate:
		return "private"
	case telego.ChatTypeGroup, telego.ChatTypeSupergroup:
		return "group"
	default:
		return ""
	}
}

func formatUserName(u *telego.User) string {
	if u == nil {
		return ""
	}
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	switch {
	case name != "" && u.Username != "":
		return name + " (@" + u.Username + ")"
	case name != "":
		return name
	case u.Username != "":
		return "@" + u.Username
	default:
		return ""
	}
}

func (c *Channel) takeMyChatMember(ctx context.Context, updateID int, mc *telego.ChatMemberUpdated, accept func(context.Context, channel.Inbound) error) error {
	if chatKind(mc.Chat.Type) != "group" {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	wasActive, wasAdmin, oldOK := chatMemberState(mc.OldChatMember)
	nowActive, nowAdmin, newOK := chatMemberState(mc.NewChatMember)
	if !oldOK || !newOK || (wasActive == nowActive && (!nowActive || wasAdmin == nowAdmin)) {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	if nowActive {
		c.groups.setAdmin(mc.Chat.ID, nowAdmin)
	} else {
		c.groups.evict(mc.Chat.ID)
	}
	return accept(ctx, channel.Inbound{
		ID:         fmt.Sprintf("member:%d:%d", mc.Chat.ID, updateID),
		Sender:     strconv.FormatInt(mc.From.ID, 10),
		SenderName: formatUserName(&mc.From),
		Address:    strconv.FormatInt(mc.Chat.ID, 10),
		ChatKind:   "group",
		ChatTitle:  mc.Chat.Title,
		BotAdmin:   nowActive && nowAdmin,
		Membership: &channel.MembershipChange{
			Joined:  nowActive,
			IsAdmin: nowActive && nowAdmin,
			AddedBy: strconv.FormatInt(mc.From.ID, 10),
			Title:   mc.Chat.Title,
		},
	})
}

func chatMemberState(member telego.ChatMember) (joined, admin, ok bool) {
	if member == nil {
		return false, false, false
	}
	switch member.MemberStatus() {
	case telego.MemberStatusAdministrator, telego.MemberStatusCreator:
		return true, true, true
	case telego.MemberStatusMember:
		return true, false, true
	case telego.MemberStatusRestricted:
		return member.MemberIsMember(), false, true
	case telego.MemberStatusLeft, telego.MemberStatusBanned:
		return false, false, true
	default:
		return false, false, false
	}
}

func (c *Channel) botIdentity(ctx context.Context) (int64, string) {
	c.meMu.Lock()
	defer c.meMu.Unlock()
	if c.meKnown {
		return c.botID, c.botUsername
	}
	me, err := getMe(ctx, c.bot)
	if err != nil {
		c.log.Warn("telegram getMe for group identity failed", "error", err)
		return 0, ""
	}
	c.botID = me.ID
	c.botUsername = me.Username
	c.meKnown = true
	return c.botID, c.botUsername
}

func isMentionedOrRepliedToBot(m *telego.Message, botID int64, botUsername string) bool {
	if isReplyToBot(m, botID, botUsername) {
		return true
	}
	if hasBotMentionEntity(m.Text, m.Entities, botID, botUsername) ||
		hasBotMentionEntity(m.Caption, m.CaptionEntities, botID, botUsername) {
		return true
	}
	return botUsername != "" && (containsAtMention(m.Text, botUsername) || containsAtMention(m.Caption, botUsername))
}

func isReplyToBot(m *telego.Message, botID int64, botUsername string) bool {
	rt := m.ReplyToMessage
	if rt == nil || rt.ForumTopicCreated != nil || rt.From == nil {
		return false
	}
	if botID != 0 && rt.From.ID == botID {
		return true
	}
	return botUsername != "" && strings.EqualFold(rt.From.Username, botUsername)
}

func hasBotMentionEntity(text string, entities []telego.MessageEntity, botID int64, botUsername string) bool {
	if len(entities) == 0 {
		return false
	}
	u := units(text)
	for _, e := range entities {
		if entityMentionsBot(u, e, botID, botUsername) {
			return true
		}
	}
	return false
}

func entityMentionsBot(u []uint16, e telego.MessageEntity, botID int64, botUsername string) bool {
	if e.Type == telego.EntityTypeTextMention {
		return e.User != nil && botID != 0 && e.User.ID == botID
	}
	if botUsername == "" || e.Offset < 0 || e.Length < 1 || e.Offset+e.Length > len(u) {
		return false
	}
	seg := decode(u[e.Offset : e.Offset+e.Length])
	switch e.Type {
	case telego.EntityTypeMention:
		return strings.EqualFold(seg, "@"+botUsername)
	case telego.EntityTypeBotCommand:
		_, target, _ := strings.Cut(seg, "@")
		return target != "" && strings.EqualFold(target, botUsername)
	default:
		return false
	}
}

func containsAtMention(text, username string) bool {
	if text == "" || username == "" {
		return false
	}
	lower := strings.ToLower(text)
	needle := "@" + strings.ToLower(username)
	for start := 0; start < len(lower); {
		idx := strings.Index(lower[start:], needle)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(needle)
		prevOK := pos == 0 || !isTelegramUsernameByte(lower[pos-1])
		nextOK := end == len(lower) || !isTelegramUsernameByte(lower[end])
		if prevOK && nextOK {
			return true
		}
		start = pos + 1
	}
	return false
}

func isTelegramUsernameByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}
