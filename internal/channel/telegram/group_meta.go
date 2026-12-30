package telegram

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"

	"github.com/duq-ecosystem/duq/internal/channel"
)

const (
	chatMetaTTL         = 5 * time.Minute
	chatContextMaxRunes = 500
)

type groupMetaCache struct {
	mu    sync.Mutex
	chats map[int64]*groupMeta
}

type groupMeta struct {
	title      string
	desc       string
	pinned     string
	isAdmin    bool
	adminKnown bool
	fetchedAt  time.Time
	seq        uint64
	topics     map[int]topicMeta
}

type topicMeta struct {
	name   string
	pinned string
}

func newGroupMetaCache() *groupMetaCache {
	return &groupMetaCache{chats: map[int64]*groupMeta{}}
}

func (m *groupMetaCache) ensure(chatID int64) *groupMeta {
	meta := m.chats[chatID]
	if meta == nil {
		meta = &groupMeta{topics: map[int]topicMeta{}}
		m.chats[chatID] = meta
	}
	return meta
}

func (m *groupMetaCache) evict(chatID int64) {
	m.mu.Lock()
	delete(m.chats, chatID)
	m.mu.Unlock()
}

func (m *groupMetaCache) setAdmin(chatID int64, isAdmin bool) {
	m.mu.Lock()
	meta := m.ensure(chatID)
	meta.isAdmin = isAdmin
	meta.adminKnown = true
	m.mu.Unlock()
}

func (m *groupMetaCache) ensureTopicNameIfEmpty(chatID int64, threadID int, name string) {
	if threadID <= 0 || name == "" {
		return
	}
	m.mu.Lock()
	meta := m.ensure(chatID)
	if meta.topics[threadID].name == "" {
		meta.setTopicName(threadID, name)
	}
	m.mu.Unlock()
}

func (g *groupMeta) setTopicName(threadID int, name string) {
	tm := g.topics[threadID]
	tm.name = name
	g.topics[threadID] = tm
}

func (g *groupMeta) setTopicPinned(threadID int, pinned string) {
	tm := g.topics[threadID]
	tm.pinned = pinned
	g.topics[threadID] = tm
}

func (c *Channel) ensureGroupMeta(ctx context.Context, chat telego.Chat) {
	seq, fresh := c.isGroupMetaFresh(chat)
	if fresh {
		return
	}
	info, err := c.bot.GetChat(ctx, &telego.GetChatParams{ChatID: tu.ID(chat.ID)})
	if err != nil && ctx.Err() != nil {
		return
	}
	isAdmin, adminOK := c.fetchBotAdmin(ctx, chat.ID)
	if ctx.Err() != nil {
		return
	}
	c.storeGroupMeta(chat, info, seq, err, isAdmin, adminOK)
}

func (c *Channel) fetchBotAdmin(ctx context.Context, chatID int64) (isAdmin, ok bool) {
	botID, _ := c.botIdentity(ctx)
	if botID == 0 {
		return false, false
	}
	member, err := c.bot.GetChatMember(ctx, &telego.GetChatMemberParams{
		ChatID: tu.ID(chatID),
		UserID: botID,
	})
	if err != nil {
		c.log.Debug("telegram getChatMember metadata skipped", "chat_id", chatID, "error", err)
		return false, false
	}
	_, admin, valid := chatMemberState(member)
	return admin, valid
}

func (c *Channel) cachedBotAdmin(chatID int64) bool {
	c.groups.mu.Lock()
	meta := c.groups.chats[chatID]
	var isAdmin bool
	if meta != nil {
		isAdmin = meta.isAdmin
	}
	c.groups.mu.Unlock()
	return isAdmin
}

func (c *Channel) isGroupMetaFresh(chat telego.Chat) (uint64, bool) {
	c.groups.mu.Lock()
	defer c.groups.mu.Unlock()
	meta := c.groups.chats[chat.ID]
	if meta == nil {
		return 0, false
	}
	if meta.fetchedAt.IsZero() || time.Since(meta.fetchedAt) >= chatMetaTTL {
		return meta.seq, false
	}
	if meta.title == "" && chat.Title != "" {
		meta.title = chat.Title
	}
	return meta.seq, true
}

func (c *Channel) storeGroupMeta(chat telego.Chat, info *telego.ChatFullInfo, beforeSeq uint64, err error, isAdmin, adminOK bool) {
	c.groups.mu.Lock()
	defer c.groups.mu.Unlock()
	meta := c.groups.ensure(chat.ID)
	meta.fetchedAt = time.Now()
	if adminOK {
		meta.isAdmin = isAdmin
		meta.adminKnown = true
	}
	if err != nil {
		c.log.Debug("telegram getChat metadata skipped", "chat_id", chat.ID, "error", err)
		if meta.title == "" && chat.Title != "" {
			meta.title = chat.Title
		}
		return
	}
	if info == nil {
		return
	}
	meta.desc = strings.TrimSpace(info.Description)
	if meta.seq == beforeSeq {
		meta.title = cmp.Or(info.Title, meta.title, chat.Title)
		meta.pinned = messagePlainText(info.PinnedMessage)
	}
}

func (c *Channel) recordReplyTopic(m *telego.Message) {
	if m.MessageThreadID <= 0 || m.ReplyToMessage == nil || m.ReplyToMessage.ForumTopicCreated == nil {
		return
	}
	name := m.ReplyToMessage.ForumTopicCreated.Name
	if name == "" {
		return
	}
	c.groups.mu.Lock()
	c.groups.ensure(m.Chat.ID).setTopicName(m.MessageThreadID, name)
	c.groups.mu.Unlock()
}

func (c *Channel) cachedChatTitle(chat telego.Chat, isTopic bool, threadID int) string {
	kind := chatKind(chat.Type)
	if kind != "group" && !isTopicAddress(chat, isTopic, threadID) {
		return ""
	}
	c.groups.mu.Lock()
	meta := c.groups.chats[chat.ID]
	var title, topicName string
	if meta != nil {
		if kind == "group" {
			title = meta.title
		}
		if isTopic && threadID > 0 {
			topicName = meta.topics[threadID].name
		}
	}
	c.groups.mu.Unlock()
	if kind == "group" {
		title = cmp.Or(title, chat.Title)
	}
	if topicName == "" {
		return title
	}
	if title == "" {
		return topicName
	}
	return title + " / " + topicName
}

func (c *Channel) cachedGroupContext(chatID int64, isTopic bool, threadID int) string {
	c.groups.mu.Lock()
	meta := c.groups.chats[chatID]
	if meta == nil {
		c.groups.mu.Unlock()
		return ""
	}
	desc := meta.desc
	pinned := meta.pinned
	var topicPinned string
	if isTopic && threadID > 0 {
		topicPinned = meta.topics[threadID].pinned
	}
	c.groups.mu.Unlock()

	var parts []string
	if desc != "" {
		parts = append(parts, "description: "+truncateRunes(desc, chatContextMaxRunes))
	}
	if pinned != "" {
		parts = append(parts, "pinned: "+truncateRunes(pinned, chatContextMaxRunes))
	}
	if isTopic && topicPinned != "" && topicPinned != pinned {
		parts = append(parts, "topic pinned: "+truncateRunes(topicPinned, chatContextMaxRunes))
	}
	return strings.Join(parts, "\n")
}

func (c *Channel) takeMetaServiceMessage(ctx context.Context, updateID int, m *telego.Message, kind string, accept func(context.Context, channel.Inbound) error) error {
	isTopic, threadID, emit := metaServiceTarget(m, kind)
	if !emit {
		if kind == "group" && m.GeneralForumTopicUnhidden != nil {
			c.groups.ensureTopicNameIfEmpty(m.Chat.ID, 1, "General")
		}
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	if kind == "group" {
		c.ensureGroupMeta(ctx, m.Chat)
	}
	c.applyServiceMeta(m, kind)
	var chatContext string
	var botAdmin bool
	if kind == "group" {
		chatContext = c.cachedGroupContext(m.Chat.ID, isTopic, threadID)
		botAdmin = c.cachedBotAdmin(m.Chat.ID)
	}
	return accept(ctx, channel.Inbound{
		ID:            fmt.Sprintf("meta:%d:%d", m.Chat.ID, updateID),
		Sender:        strconv.FormatInt(m.From.ID, 10),
		SenderName:    formatUserName(m.From),
		Address:       inboundAddress(m.Chat, isTopic, threadID),
		ParentAddress: inboundParentAddress(m.Chat, isTopic, threadID),
		ChatKind:      kind,
		ChatTitle:     c.cachedChatTitle(m.Chat, isTopic, threadID),
		ChatContext:   chatContext,
		Addressed:     kind == "private",
		BotAdmin:      botAdmin,
	})
}

func metaServiceTarget(m *telego.Message, kind string) (isTopic bool, threadID int, emit bool) {
	if isTopic, threadID, ok := forumTopicServiceTarget(m); ok {
		return isTopic, threadID, kind == "group" || isTopic
	}
	if kind == "group" && (m.NewChatTitle != "" || m.PinnedMessage != nil) {
		return m.IsTopicMessage, m.MessageThreadID, true
	}
	return false, 0, false
}

func forumTopicServiceTarget(m *telego.Message) (isTopic bool, threadID int, ok bool) {
	if m.ForumTopicCreated != nil && m.ForumTopicCreated.Name != "" {
		tid := cmp.Or(m.MessageThreadID, m.MessageID)
		return tid > 0, tid, true
	}
	if m.ForumTopicEdited != nil && m.ForumTopicEdited.Name != "" {
		return m.MessageThreadID > 0, m.MessageThreadID, true
	}
	return false, 0, false
}

func (c *Channel) applyServiceMeta(m *telego.Message, kind string) {
	c.groups.mu.Lock()
	defer c.groups.mu.Unlock()
	meta := c.groups.ensure(m.Chat.ID)
	meta.seq++
	if kind == "group" {
		if m.NewChatTitle != "" {
			meta.title = m.NewChatTitle
		} else if meta.title == "" && m.Chat.Title != "" {
			meta.title = m.Chat.Title
		}
		applyPinnedServiceMeta(meta, m)
	}
	applyTopicServiceMeta(meta, m)
}

func applyTopicServiceMeta(meta *groupMeta, m *telego.Message) {
	if m.ForumTopicCreated != nil && m.ForumTopicCreated.Name != "" {
		threadID := cmp.Or(m.MessageThreadID, m.MessageID)
		if threadID > 0 {
			meta.setTopicName(threadID, m.ForumTopicCreated.Name)
		}
	}
	if m.ForumTopicEdited != nil && m.ForumTopicEdited.Name != "" && m.MessageThreadID > 0 {
		meta.setTopicName(m.MessageThreadID, m.ForumTopicEdited.Name)
	}
}

func applyPinnedServiceMeta(meta *groupMeta, m *telego.Message) {
	if m.PinnedMessage == nil {
		return
	}
	pm := m.PinnedMessage.Message()
	if pm == nil {
		return
	}
	pinText := messagePlainText(pm)
	if m.IsTopicMessage && m.MessageThreadID > 0 {
		meta.setTopicPinned(m.MessageThreadID, pinText)
		return
	}
	meta.pinned = pinText
}

func messagePlainText(m *telego.Message) string {
	if m == nil {
		return ""
	}
	if m.Text != "" {
		return m.Text
	}
	if m.Caption != "" {
		return m.Caption
	}
	return richMessageText(m.RichMessage)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}
