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
	title     string
	desc      string
	pinned    string
	fetchedAt time.Time
	seq       uint64
	topics    map[int]topicMeta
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
	c.storeGroupMeta(chat, info, seq, err)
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

func (c *Channel) storeGroupMeta(chat telego.Chat, info *telego.ChatFullInfo, beforeSeq uint64, err error) {
	c.groups.mu.Lock()
	defer c.groups.mu.Unlock()
	meta := c.groups.ensure(chat.ID)
	meta.fetchedAt = time.Now()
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

func (c *Channel) cachedGroupTitle(chat telego.Chat, isTopic bool, threadID int) string {
	if chatKind(chat.Type) != "group" {
		return ""
	}
	c.groups.mu.Lock()
	meta := c.groups.chats[chat.ID]
	var title, topicName string
	if meta != nil {
		title = meta.title
		if isTopic && threadID > 0 {
			topicName = meta.topics[threadID].name
		}
	}
	c.groups.mu.Unlock()
	title = cmp.Or(title, chat.Title)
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

func (c *Channel) takeGroupServiceMessage(ctx context.Context, updateID int, m *telego.Message, accept func(context.Context, channel.Inbound) error) error {
	isTopic, threadID, emit := groupMetaServiceTarget(m)
	if !emit {
		if m.GeneralForumTopicUnhidden != nil {
			c.groups.ensureTopicNameIfEmpty(m.Chat.ID, 1, "General")
		}
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	c.ensureGroupMeta(ctx, m.Chat)
	c.applyGroupServiceMeta(m)
	return accept(ctx, channel.Inbound{
		ID:          fmt.Sprintf("meta:%d:%d", m.Chat.ID, updateID),
		Sender:      strconv.FormatInt(m.From.ID, 10),
		SenderName:  formatUserName(m.From),
		Address:     inboundAddress(m.Chat, isTopic, threadID),
		ChatKind:    "group",
		ChatTitle:   c.cachedGroupTitle(m.Chat, isTopic, threadID),
		ChatContext: c.cachedGroupContext(m.Chat.ID, isTopic, threadID),
	})
}

func groupMetaServiceTarget(m *telego.Message) (isTopic bool, threadID int, emit bool) {
	switch {
	case m.ForumTopicCreated != nil && m.ForumTopicCreated.Name != "":
		tid := m.MessageThreadID
		if tid == 0 {
			tid = m.MessageID
		}
		return tid > 0, tid, true
	case m.ForumTopicEdited != nil && m.ForumTopicEdited.Name != "":
		return m.MessageThreadID > 0, m.MessageThreadID, true
	case m.NewChatTitle != "", m.PinnedMessage != nil:
		return m.IsTopicMessage, m.MessageThreadID, true
	default:
		return false, 0, false
	}
}

func (c *Channel) applyGroupServiceMeta(m *telego.Message) {
	c.groups.mu.Lock()
	defer c.groups.mu.Unlock()
	meta := c.groups.ensure(m.Chat.ID)
	meta.seq++
	if m.NewChatTitle != "" {
		meta.title = m.NewChatTitle
	} else if meta.title == "" && m.Chat.Title != "" {
		meta.title = m.Chat.Title
	}
	applyTopicServiceMeta(meta, m)
	applyPinnedServiceMeta(meta, m)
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
