package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// poll asks Telegram by a long poll for the updates of the kinds allowed from offset on.
func (c *Channel) poll(ctx context.Context, offset int, allowed ...string) ([]telego.Update, error) {
	return c.updates(ctx, &telego.GetUpdatesParams{Offset: offset, Timeout: int(c.vars.PollTimeout.Positive), AllowedUpdates: allowed})
}

// updates asks Telegram for the updates params name, each call bounded by the long poll and its grace. A failed call is
// repeated as it was after a growing pause; a call whose token Telegram rejects ends it with an error that names the
// channel's credential, and the end of ctx with the error of ctx.
func (c *Channel) updates(ctx context.Context, params *telego.GetUpdatesParams) ([]telego.Update, error) {
	var failed bool
	updates, err := backoff.Retry(ctx, func() ([]telego.Update, error) {
		callCtx, cancel := context.WithTimeout(ctx, c.vars.PollTimeout.Duration()+c.vars.PollGrace.Duration())
		defer cancel()
		updates, err := c.bot.GetUpdates(callCtx, params)
		if rejectsToken(err) {
			return nil, backoff.Permanent(refused(err))
		}
		return updates, err
	},
		backoff.WithBackOff(backoff.NewExponentialBackOff()),
		backoff.WithMaxElapsedTime(0),
		backoff.WithNotify(func(err error, _ time.Duration) {
			failed = true
			c.log.Warn("telegram poll failed", "error", err)
		}),
	)
	if err == nil && failed {
		select {
		case c.recovered <- struct{}{}:
		default:
		}
	}
	return updates, err
}

// private reports whether m is a message of a user in a private chat.
func private(m *telego.Message) bool {
	kind, ok := acceptableMessage(m)
	return ok && kind == "private"
}

func acceptableMessage(m *telego.Message) (string, bool) {
	if m == nil || m.From == nil || m.From.IsBot || isServiceMessage(m) {
		return "", false
	}
	kind := chatKind(m.Chat.Type)
	return kind, kind != ""
}

func isServiceMessage(m *telego.Message) bool {
	return m.PinnedMessage != nil ||
		m.NewChatTitle != "" ||
		len(m.NewChatMembers) > 0 ||
		m.LeftChatMember != nil ||
		m.GroupChatCreated ||
		m.SupergroupChatCreated ||
		m.MigrateToChatID != 0 ||
		m.MigrateFromChatID != 0 ||
		isForumServiceMessage(m)
}

func isForumServiceMessage(m *telego.Message) bool {
	return m.ForumTopicCreated != nil ||
		m.ForumTopicClosed != nil ||
		m.ForumTopicReopened != nil ||
		m.ForumTopicEdited != nil ||
		m.GeneralForumTopicHidden != nil ||
		m.GeneralForumTopicUnhidden != nil
}

// Receive receives updates by long polling until ctx ends, when it returns the error of ctx, and hands every supported
// message, callback query, reaction, and bot membership update to accept. An update is confirmed to Telegram, by the
// offset of the next call, only after accept returned nil.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	offset := 0
	for ctx.Err() == nil {
		updates, err := c.poll(ctx, offset, "message", "edited_message", "callback_query", "message_reaction", "my_chat_member")
		if err != nil {
			return err
		}
		for _, u := range updates {
			if err := c.take(ctx, u, accept); err != nil {
				return err
			}
			offset = u.UpdateID + 1
		}
	}
	return ctx.Err()
}

// take acts on one update: membership updates, callback queries, reactions, edited live-location fixes, or messages in
// private/group/supergroup chats go to accept, and every other update is ignored.
func (c *Channel) take(ctx context.Context, u telego.Update, accept func(context.Context, channel.Inbound) error) error {
	if mc := u.MyChatMember; mc != nil {
		return c.takeMyChatMember(ctx, u.UpdateID, mc, accept)
	}
	if cq := u.CallbackQuery; cq != nil {
		return c.takeCallback(ctx, u.UpdateID, cq, accept)
	}
	if mr := u.MessageReaction; mr != nil {
		return c.takeReaction(ctx, u.UpdateID, mr, accept)
	}
	if em := u.EditedMessage; em != nil {
		return c.takeEditedLocation(ctx, u.UpdateID, em, accept)
	}
	return c.takeMessage(ctx, u.UpdateID, u.Message, accept)
}

func (c *Channel) takeEditedLocation(ctx context.Context, updateID int, m *telego.Message, accept func(context.Context, channel.Inbound) error) error {
	if m == nil || m.From == nil || m.From.IsBot || (m.Location == nil && m.Venue == nil) {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	kind := chatKind(m.Chat.Type)
	if kind == "" {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	in := c.inboundMessage(ctx, m, kind)
	in.ID = fmt.Sprintf("%d/%d/live:%d", m.Chat.ID, m.MessageID, updateID)
	if in.Location != nil {
		in.Location.Live = true
		in.Location.LiveEdit = true
	}
	return accept(ctx, in)
}

func (c *Channel) takeMessage(ctx context.Context, updateID int, m *telego.Message, accept func(context.Context, channel.Inbound) error) error {
	if m == nil || m.From == nil || m.From.IsBot {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	kind := chatKind(m.Chat.Type)
	if kind == "" {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	if isServiceMessage(m) {
		if kind == "group" || (kind == "private" && isForumServiceMessage(m)) {
			return c.takeMetaServiceMessage(ctx, updateID, m, kind, accept)
		}
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	in := c.inboundMessage(ctx, m, kind)
	if m.Voice != nil {
		voice, err := c.downloadVoice(ctx, m.Voice)
		if err != nil {
			return err
		}
		in.Voice = voice
	}
	if err := c.attachMedia(ctx, m, &in); err != nil {
		return err
	}
	return accept(ctx, in)
}

func (c *Channel) inboundMessage(ctx context.Context, m *telego.Message, kind string) channel.Inbound {
	var botID int64
	var botUsername, chatContext string
	var botAdmin bool
	if kind == "group" {
		botID, botUsername = c.botIdentity(ctx)
		c.ensureGroupMeta(ctx, m.Chat)
		chatContext = c.cachedGroupContext(m.Chat.ID, m.IsTopicMessage, m.MessageThreadID)
		botAdmin = c.cachedBotAdmin(m.Chat.ID)
	}
	if kind == "group" || (kind == "private" && m.IsTopicMessage && m.MessageThreadID > 0) {
		c.recordReplyTopic(m)
	}
	chatTitle := c.cachedChatTitle(m.Chat, m.IsTopicMessage, m.MessageThreadID)
	name, words, cmdAddressed := c.parseCommand(m, kind, botUsername)
	return channel.Inbound{
		ID:            strconv.FormatInt(m.Chat.ID, 10) + "/" + strconv.Itoa(m.MessageID),
		Sender:        strconv.FormatInt(m.From.ID, 10),
		SenderName:    formatUserName(m.From),
		Address:       inboundAddress(m.Chat, m.IsTopicMessage, m.MessageThreadID),
		ParentAddress: inboundParentAddress(m.Chat, m.IsTopicMessage, m.MessageThreadID),
		Text:          messagePlainText(m),
		Command:       name,
		Words:         words,
		Language:      m.From.LanguageCode,
		MessageID:     strconv.Itoa(m.MessageID),
		Reply:         extractReplyInfo(m),
		ChatKind:      kind,
		ChatTitle:     chatTitle,
		ChatContext:   chatContext,
		Addressed:     kind == "private" || cmdAddressed || isMentionedOrRepliedToBot(m, botID, botUsername),
		BotAdmin:      botAdmin,
		Location:      extractLocationInfo(m),
	}
}

func extractLocationInfo(m *telego.Message) *channel.LocationInfo {
	if m == nil {
		return nil
	}
	if m.Venue != nil {
		return &channel.LocationInfo{
			Latitude:       m.Venue.Location.Latitude,
			Longitude:      m.Venue.Location.Longitude,
			AccuracyMeters: m.Venue.Location.HorizontalAccuracy,
			Title:          m.Venue.Title,
			Address:        m.Venue.Address,
		}
	}
	if m.Location != nil {
		return &channel.LocationInfo{
			Latitude:       m.Location.Latitude,
			Longitude:      m.Location.Longitude,
			AccuracyMeters: m.Location.HorizontalAccuracy,
			Live:           m.Location.LivePeriod > 0,
		}
	}
	return nil
}

func (c *Channel) takeReaction(ctx context.Context, updateID int, mr *telego.MessageReactionUpdated, accept func(context.Context, channel.Inbound) error) error {
	kind := chatKind(mr.Chat.Type)
	if mr.User == nil || mr.User.IsBot || kind == "" {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	var chatTitle, chatContext string
	var botAdmin bool
	if kind == "group" {
		c.ensureGroupMeta(ctx, mr.Chat)
		chatTitle = c.cachedChatTitle(mr.Chat, false, 0)
		chatContext = c.cachedGroupContext(mr.Chat.ID, false, 0)
		botAdmin = c.cachedBotAdmin(mr.Chat.ID)
	}
	msgID := strconv.Itoa(mr.MessageID)
	return accept(ctx, channel.Inbound{
		ID:          fmt.Sprintf("react:%d:%d:%d", mr.Chat.ID, mr.MessageID, updateID),
		Sender:      strconv.FormatInt(mr.User.ID, 10),
		SenderName:  formatUserName(mr.User),
		Address:     strconv.FormatInt(mr.Chat.ID, 10),
		MessageID:   msgID,
		Language:    mr.User.LanguageCode,
		Reaction:    &channel.ReactionInfo{MessageID: msgID, Emoji: formatReactions(mr.NewReaction)},
		ChatKind:    kind,
		ChatTitle:   chatTitle,
		ChatContext: chatContext,
		Addressed:   kind == "private",
		BotAdmin:    botAdmin,
	})
}

func formatReactions(list []telego.ReactionType) string {
	if len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, rt := range list {
		switch r := rt.(type) {
		case *telego.ReactionTypeEmoji:
			if r.Emoji != "" {
				parts = append(parts, r.Emoji)
			}
		case *telego.ReactionTypeCustomEmoji:
			if r.CustomEmojiID != "" {
				parts = append(parts, "custom:"+r.CustomEmojiID)
			}
		case *telego.ReactionTypePaid:
			parts = append(parts, "paid")
		}
	}
	return strings.Join(parts, " ")
}

func extractReplyInfo(m *telego.Message) *channel.ReplyInfo {
	rt := m.ReplyToMessage
	if rt != nil && rt.ForumTopicCreated != nil {
		rt = nil
	}
	if rt == nil && m.Quote == nil && m.ForwardOrigin == nil {
		return nil
	}
	info := &channel.ReplyInfo{}
	if rt != nil {
		info.MessageID = strconv.Itoa(rt.MessageID)
		info.Sender = userDisplayName(rt.From)
		info.Text = messagePlainText(rt)
	}
	if m.Quote != nil {
		info.Quote = m.Quote.Text
		if info.Quote == "" && len(m.Quote.RichTexts) > 0 {
			info.Quote = richTextsText(m.Quote.RichTexts, "\n")
		}
	}
	if m.ForwardOrigin != nil {
		info.ForwardedFrom = forwardOriginName(m.ForwardOrigin)
	}
	return info
}

func userDisplayName(u *telego.User) string {
	if u == nil {
		return ""
	}
	if name := formatUserName(u); name != "" {
		return name
	}
	return strconv.FormatInt(u.ID, 10)
}

func forwardOriginName(origin telego.MessageOrigin) string {
	switch o := origin.(type) {
	case *telego.MessageOriginUser:
		return userDisplayName(&o.SenderUser)
	case *telego.MessageOriginHiddenUser:
		return o.SenderUserName
	case *telego.MessageOriginChat:
		if o.SenderChat.Title != "" {
			return o.SenderChat.Title
		}
		return o.AuthorSignature
	case *telego.MessageOriginChannel:
		if o.Chat.Title != "" {
			return o.Chat.Title
		}
		return o.AuthorSignature
	default:
		return ""
	}
}

var errFileTooLarge = errors.New("file exceeds size limit")

func (c *Channel) downloadVoice(ctx context.Context, v *telego.Voice) (*channel.VoiceAttachment, error) {
	maxBytes := int64(c.vars.VoiceMaxBytes)
	data, err := c.downloadFile(ctx, v.FileID, v.FileSize, maxBytes)
	if errors.Is(err, errFileTooLarge) {
		return nil, fmt.Errorf("telegram voice attachment (%d bytes) exceeds DUQ_VOICE_MAX_BYTES (%d)", v.FileSize, maxBytes)
	}
	if err != nil {
		return nil, fmt.Errorf("telegram download voice: %w", err)
	}
	mimeType := v.MimeType
	if mimeType == "" {
		mimeType = "audio/ogg"
	}
	return &channel.VoiceAttachment{Audio: data, MimeType: mimeType}, nil
}

func (c *Channel) attachMedia(ctx context.Context, m *telego.Message, in *channel.Inbound) error {
	maxBytes := int64(c.vars.MediaMaxBytes)
	switch {
	case len(m.Photo) > 0:
		best := m.Photo[len(m.Photo)-1]
		data, err := c.downloadFile(ctx, best.FileID, int64(best.FileSize), maxBytes)
		if errors.Is(err, errFileTooLarge) {
			in.AttachmentError = fmt.Sprintf("Photo is too large (limit is %d bytes).", maxBytes)
			return nil
		}
		if err != nil {
			return fmt.Errorf("telegram download photo: %w", err)
		}
		mimeType := detectMime("photo.jpg", "", data)
		in.Attachments = append(in.Attachments, channel.Attachment{
			Name:     "photo.jpg",
			MimeType: mimeType,
			Data:     data,
		})
	case m.Document != nil:
		doc := m.Document
		data, err := c.downloadFile(ctx, doc.FileID, doc.FileSize, maxBytes)
		if errors.Is(err, errFileTooLarge) {
			in.AttachmentError = fmt.Sprintf("File %q is too large (limit is %d bytes).", doc.FileName, maxBytes)
			return nil
		}
		if err != nil {
			return fmt.Errorf("telegram download document: %w", err)
		}
		name := doc.FileName
		if name == "" {
			name = "file"
		}
		mimeType := detectMime(name, doc.MimeType, data)
		in.Attachments = append(in.Attachments, channel.Attachment{
			Name:     name,
			MimeType: mimeType,
			Data:     data,
		})
	case m.Sticker != nil:
		return c.attachSticker(ctx, m.Sticker, maxBytes, in)
	case m.Animation != nil:
		return c.attachAnimation(ctx, m.Animation, maxBytes, in)
	}
	return nil
}

func (c *Channel) attachSticker(ctx context.Context, s *telego.Sticker, maxBytes int64, in *channel.Inbound) error {
	in.MediaMeta = fmt.Sprintf("[sticker emoji=%q set=%q file_id=%q animated=%t video=%t]", s.Emoji, s.SetName, s.FileID, s.IsAnimated, s.IsVideo)
	if !s.IsAnimated && !s.IsVideo {
		data, _, err := c.downloadFileWithPath(ctx, s.FileID, int64(s.FileSize), maxBytes)
		if errors.Is(err, errFileTooLarge) {
			in.AttachmentError = fmt.Sprintf("Sticker is too large (limit is %d bytes).", maxBytes)
			return nil
		}
		if err != nil {
			return fmt.Errorf("telegram download sticker: %w", err)
		}
		in.Attachments = append(in.Attachments, channel.Attachment{Name: "sticker.webp", MimeType: "image/webp", Data: data})
		return nil
	}
	if s.Thumbnail == nil {
		return nil
	}
	data, filePath, err := c.downloadFileWithPath(ctx, s.Thumbnail.FileID, int64(s.Thumbnail.FileSize), maxBytes)
	if errors.Is(err, errFileTooLarge) {
		in.AttachmentError = fmt.Sprintf("Sticker thumbnail is too large (limit is %d bytes).", maxBytes)
		return nil
	}
	if err != nil {
		return fmt.Errorf("telegram download sticker thumbnail: %w", err)
	}
	name, mimeType := thumbAsset("sticker_thumb", filePath)
	in.Attachments = append(in.Attachments, channel.Attachment{Name: name, MimeType: mimeType, Data: data})
	return nil
}

func (c *Channel) attachAnimation(ctx context.Context, a *telego.Animation, maxBytes int64, in *channel.Inbound) error {
	in.MediaMeta = fmt.Sprintf("[animation file_id=%q mime=%q name=%q]", a.FileID, a.MimeType, a.FileName)
	if a.MimeType == "image/gif" && a.FileSize <= maxBytes {
		data, _, err := c.downloadFileWithPath(ctx, a.FileID, a.FileSize, maxBytes)
		if err == nil {
			in.Attachments = append(in.Attachments, channel.Attachment{Name: "animation.gif", MimeType: "image/gif", Data: data})
			return nil
		}
		if !errors.Is(err, errFileTooLarge) {
			return fmt.Errorf("telegram download animation: %w", err)
		}
	}
	if a.Thumbnail != nil {
		data, filePath, err := c.downloadFileWithPath(ctx, a.Thumbnail.FileID, int64(a.Thumbnail.FileSize), maxBytes)
		if errors.Is(err, errFileTooLarge) {
			in.AttachmentError = fmt.Sprintf("Animation is too large (limit is %d bytes).", maxBytes)
			return nil
		}
		if err != nil {
			return fmt.Errorf("telegram download animation thumbnail: %w", err)
		}
		name, mimeType := thumbAsset("animation_thumb", filePath)
		in.Attachments = append(in.Attachments, channel.Attachment{Name: name, MimeType: mimeType, Data: data})
		return nil
	}
	if a.FileSize > maxBytes {
		in.AttachmentError = fmt.Sprintf("Animation is too large (limit is %d bytes).", maxBytes)
	}
	return nil
}

func thumbAsset(base, filePath string) (name, mimeType string) {
	lower := strings.ToLower(filePath)
	if strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") {
		return base + ".jpg", "image/jpeg"
	}
	if strings.HasSuffix(lower, ".png") {
		return base + ".png", "image/png"
	}
	return base + ".webp", "image/webp"
}

func (c *Channel) downloadFile(ctx context.Context, fileID string, reportedSize, maxBytes int64) ([]byte, error) {
	data, _, err := c.downloadFileWithPath(ctx, fileID, reportedSize, maxBytes)
	return data, err
}

func (c *Channel) downloadFileWithPath(ctx context.Context, fileID string, reportedSize, maxBytes int64) ([]byte, string, error) {
	if reportedSize > maxBytes {
		return nil, "", errFileTooLarge
	}
	file, err := c.bot.GetFile(ctx, &telego.GetFileParams{FileID: fileID})
	if err != nil {
		return nil, "", fmt.Errorf("getFile: %w", err)
	}
	if file.FileSize > maxBytes {
		return nil, "", errFileTooLarge
	}
	callCtx, cancel := context.WithTimeout(ctx, c.vars.CallTimeout.Duration())
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, c.bot.FileDownloadURL(file.FilePath), nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := (&http.Client{Transport: c.transport}).Do(req)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close() //nolint:errcheck // best-effort close on HTTP error status.
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, "", fmt.Errorf("read body: %w", readErr)
	}
	if closeErr != nil {
		return nil, "", fmt.Errorf("close body: %w", closeErr)
	}
	if int64(len(data)) > maxBytes {
		return nil, "", errFileTooLarge
	}
	return data, file.FilePath, nil
}

func detectMime(name, declared string, data []byte) string {
	if declared != "" && declared != "application/octet-stream" {
		return declared
	}
	if ext := filepath.Ext(name); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			base, _, _ := strings.Cut(byExt, ";")
			return strings.TrimSpace(base)
		}
	}
	if len(data) > 0 {
		base, _, _ := strings.Cut(http.DetectContentType(data), ";")
		return strings.TrimSpace(base)
	}
	if declared != "" {
		return declared
	}
	return "application/octet-stream"
}

// takeCallback handles one callback query update: valid approval button presses and choice button presses in
// private, group, or supergroup chats are handed to accept and acknowledged only after accept returns nil; a failed
// acknowledgement is logged, as the press is in the journal and the acknowledgement only stops the button's spinner.
// All other callback queries are ignored.
func (c *Channel) takeCallback(ctx context.Context, updateID int, cq *telego.CallbackQuery, accept func(context.Context, channel.Inbound) error) error {
	if cq.Message == nil {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	chat := cq.Message.GetChat()
	kind := chatKind(chat.Type)
	if kind == "" {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	var isTopic bool
	var threadID int
	if msg := cq.Message.Message(); msg != nil {
		isTopic = msg.IsTopicMessage
		threadID = msg.MessageThreadID
	}
	var chatContext string
	var botAdmin bool
	if kind == "group" {
		chatContext = c.cachedGroupContext(chat.ID, isTopic, threadID)
		botAdmin = c.cachedBotAdmin(chat.ID)
	}
	in := channel.Inbound{
		ID:            "press/" + cq.ID,
		Sender:        strconv.FormatInt(cq.From.ID, 10),
		SenderName:    formatUserName(&cq.From),
		Address:       inboundAddress(chat, isTopic, threadID),
		ParentAddress: inboundParentAddress(chat, isTopic, threadID),
		Language:      cq.From.LanguageCode,
		ChatKind:      kind,
		ChatTitle:     c.cachedChatTitle(chat, isTopic, threadID),
		ChatContext:   chatContext,
		Addressed:     true,
		BotAdmin:      botAdmin,
	}
	switch {
	case strings.HasPrefix(cq.Data, choicePrefix):
		choice, _ := strings.CutPrefix(cq.Data, choicePrefix)
		in.Press = channel.ChoicePress{ID: choice}
	case strings.HasPrefix(cq.Data, channel.SayChoicePrefix):
		in.Press = channel.ChoicePress{ID: cq.Data}
	default:
		id, approved, ok := parseApprovalData(cq.Data)
		if !ok {
			c.log.Info("update ignored", "update_id", updateID)
			return nil
		}
		in.Press = channel.ApprovalPress{ID: id, Approved: approved}
	}
	if err := accept(ctx, in); err != nil {
		return err
	}
	if err := c.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{CallbackQueryID: cq.ID}); err != nil {
		c.log.Error("telegram press not acknowledged", "error", err)
	}
	return nil
}

// parseCommand returns the name of the command m begins with, the words after it, and whether it addresses this bot:
// Telegram marks a command by a bot_command entity at offset 0 (https://core.telegram.org/bots/api#messageentity).
// The name is the entity's text, measured in UTF-16 code units, after the slash and without any "@username" suffix.
func (c *Channel) parseCommand(m *telego.Message, kind, botUsername string) (name string, words []string, addressed bool) {
	src, entities := m.Text, m.Entities
	if src == "" && m.Caption != "" {
		src, entities = m.Caption, m.CaptionEntities
	}
	u := units(src)
	for _, e := range entities {
		if e.Type != telego.EntityTypeBotCommand || e.Offset != 0 {
			continue
		}
		if e.Length < 1 || e.Length > len(u) {
			c.log.Error("telegram entity outside its text", "chat", m.Chat.ID, "message", m.MessageID)
			return "", nil, false
		}
		cmd, target, hasAt := strings.Cut(decode(u[1:e.Length]), "@")
		if kind == "group" && hasAt && (botUsername == "" || !strings.EqualFold(target, botUsername)) {
			return "", nil, false
		}
		return cmd, strings.Fields(decode(u[e.Length:])), true
	}
	return "", nil, false
}
