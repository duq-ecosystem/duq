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
	return m != nil && m.From != nil && !m.From.IsBot && m.PinnedMessage == nil && m.Chat.Type == telego.ChatTypePrivate
}

// Receive receives updates by long polling until ctx ends, when it returns the error of ctx, and hands every private
// message and private approval or choice callback query to accept. An update is confirmed to Telegram, by the offset
// of the next call, only after accept returned nil. A poll that updates does not repeat ends Receive with its error.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	offset := 0
	for ctx.Err() == nil {
		updates, err := c.poll(ctx, offset, "message", "callback_query", "message_reaction")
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

// take acts on one update: a private approval or choice callback query or a message in a private chat, with its text or
// with an empty one, goes to accept with its sender, and every other update is ignored. A message is named by its chat
// and its number, a press by its callback query, never by the update, whose identifier Telegram may give again.
// accept is the one source of errors of take.
func (c *Channel) take(ctx context.Context, u telego.Update, accept func(context.Context, channel.Inbound) error) error {
	if cq := u.CallbackQuery; cq != nil {
		return c.takeCallback(ctx, u.UpdateID, cq, accept)
	}
	if mr := u.MessageReaction; mr != nil {
		return c.takeReaction(ctx, u.UpdateID, mr, accept)
	}
	m := u.Message
	if !private(m) {
		c.log.Info("update ignored", "update_id", u.UpdateID)
		return nil
	}
	name, words := c.command(m)
	text := m.Text
	if text == "" {
		text = m.Caption
	}
	in := channel.Inbound{
		ID:        strconv.FormatInt(m.Chat.ID, 10) + "/" + strconv.Itoa(m.MessageID),
		Sender:    strconv.FormatInt(m.From.ID, 10),
		Address:   strconv.FormatInt(m.Chat.ID, 10),
		Text:      text,
		Command:   name,
		Words:     words,
		Language:  m.From.LanguageCode,
		MessageID: strconv.Itoa(m.MessageID),
		Reply:     extractReplyInfo(m),
	}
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

func (c *Channel) takeReaction(ctx context.Context, updateID int, mr *telego.MessageReactionUpdated, accept func(context.Context, channel.Inbound) error) error {
	if mr.User == nil || mr.User.IsBot || mr.Chat.Type != telego.ChatTypePrivate {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	emoji := formatReactions(mr.NewReaction)
	msgID := strconv.Itoa(mr.MessageID)
	return accept(ctx, channel.Inbound{
		ID:        fmt.Sprintf("react:%d:%d:%d", mr.Chat.ID, mr.MessageID, updateID),
		Sender:    strconv.FormatInt(mr.User.ID, 10),
		Address:   strconv.FormatInt(mr.Chat.ID, 10),
		MessageID: msgID,
		Language:  mr.User.LanguageCode,
		Reaction:  &channel.ReactionInfo{MessageID: msgID, Emoji: emoji},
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
	if m.ReplyToMessage == nil && m.Quote == nil && m.ForwardOrigin == nil {
		return nil
	}
	info := &channel.ReplyInfo{}
	if rt := m.ReplyToMessage; rt != nil {
		info.MessageID = strconv.Itoa(rt.MessageID)
		info.Sender = userDisplayName(rt.From)
		info.Text = rt.Text
		if info.Text == "" {
			info.Text = rt.Caption
		}
	}
	if m.Quote != nil {
		info.Quote = m.Quote.Text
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
	if u.FirstName != "" && u.LastName != "" {
		return u.FirstName + " " + u.LastName
	}
	if u.FirstName != "" {
		return u.FirstName
	}
	if u.Username != "" {
		return u.Username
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

// takeCallback handles one callback query update: valid approval button presses and choice button presses in private
// chats are handed to accept and acknowledged only after accept returns nil; a failed acknowledgement is logged, as
// the press is in the journal and the acknowledgement only stops the button's spinner. All other callback queries are
// ignored.
func (c *Channel) takeCallback(ctx context.Context, updateID int, cq *telego.CallbackQuery, accept func(context.Context, channel.Inbound) error) error {
	if cq.Message == nil || cq.Message.GetChat().Type != telego.ChatTypePrivate {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	in := channel.Inbound{
		ID:       "press/" + cq.ID,
		Sender:   strconv.FormatInt(cq.From.ID, 10),
		Address:  strconv.FormatInt(cq.Message.GetChat().ID, 10),
		Language: cq.From.LanguageCode,
	}
	switch {
	case strings.HasPrefix(cq.Data, choicePrefix):
		choice, _ := strings.CutPrefix(cq.Data, choicePrefix)
		in.Press = channel.ChoicePress{ID: choice}
	case strings.HasPrefix(cq.Data, sayPrefix):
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

// command returns the name of the command m begins with and the words of its text after the command: Telegram marks a
// command by a bot_command entity, and m begins with one when that entity is at offset 0
// (https://core.telegram.org/bots/api#messageentity). The name is the entity's text, measured in UTF-16 code units,
// after the slash and without the bot's username after an "@". A message without that entity begins with no command,
// and its name and words are empty. An entity that does not lie inside the text marks no command and is logged.
func (c *Channel) command(m *telego.Message) (name string, words []string) {
	u := units(m.Text)
	for _, e := range m.Entities {
		if e.Type != telego.EntityTypeBotCommand || e.Offset != 0 {
			continue
		}
		if e.Length < 1 || e.Length > len(u) {
			c.log.Error("telegram entity outside its text", "chat", m.Chat.ID, "message", m.MessageID)
			return "", nil
		}
		name, _, _ = strings.Cut(decode(u[1:e.Length]), "@")
		return name, strings.Fields(decode(u[e.Length:]))
	}
	return "", nil
}
