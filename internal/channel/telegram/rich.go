package telegram

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var (
	_ channel.ReplySender    = (*Channel)(nil)
	_ channel.RichActions    = (*Channel)(nil)
	_ channel.StickerSender  = (*Channel)(nil)
	_ channel.MessageDeleter = (*Channel)(nil)
)

const (
	sayPrefix        = "say:"
	callbackMaxBytes = 64
)

// SendReply sends reply as one or more rich messages with optional reply targeting, quote, effect, and choice buttons.
func (c *Channel) SendReply(ctx context.Context, address string, reply channel.Reply) (string, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return "", forGood(err)
	}
	var rp *telego.ReplyParameters
	if err := applyReplyParams(reply.ReplyTo, reply.Quote, &rp); err != nil {
		return "", forGood(err)
	}
	markup := replyChoicesMarkup(reply.Choices)
	messages := markdown(reply.Text)
	c.clearCompaction(ctx, chatID)

	var lastID string
	for i, msg := range messages {
		params := &telego.SendRichMessageParams{
			ChatID:          tu.ID(chatID),
			MessageThreadID: threadID,
			RichMessage:     msg,
		}
		if i == 0 {
			params.ReplyParameters = rp
		}
		if i == len(messages)-1 {
			params.MessageEffectID = reply.Effect
			params.ReplyMarkup = markup
		}
		sent, sendErr := c.sendReplyPart(ctx, params)
		if sendErr != nil {
			return "", classifySendErr(sendErr)
		}
		lastID = strconv.Itoa(sent.MessageID)
	}
	return lastID, nil
}

func (c *Channel) sendReplyPart(ctx context.Context, params *telego.SendRichMessageParams) (*telego.Message, error) {
	sent, err := c.bot.SendRichMessage(ctx, params)
	if err == nil || params.ReplyParameters == nil || params.ReplyParameters.Quote == "" || !badRequest(err, "QUOTE_TEXT_INVALID") {
		return sent, err
	}
	plain := telego.RichTextPlain(params.ReplyParameters.Quote)
	richRP := *params.ReplyParameters
	richRP.Quote = ""
	richRP.QuoteRichTexts = []telego.RichText{&plain}
	params.ReplyParameters = &richRP
	sent, err = c.bot.SendRichMessage(ctx, params)
	if err == nil || !badRequest(err, "QUOTE_TEXT_INVALID") {
		return sent, err
	}
	plainRP := richRP
	plainRP.QuoteRichTexts = nil
	params.ReplyParameters = &plainRP
	return c.bot.SendRichMessage(ctx, params)
}

func replyChoicesMarkup(choices []channel.Choice) telego.ReplyMarkup {
	if len(choices) == 0 {
		return nil
	}
	row := make([]telego.InlineKeyboardButton, 0, len(choices))
	for _, ch := range choices {
		row = append(row, telego.InlineKeyboardButton{
			Text:         ch.Label,
			CallbackData: replyCallbackID(ch),
		})
	}
	return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{row}}
}

func replyCallbackID(ch channel.Choice) string {
	id := ch.ID
	switch {
	case id == "":
		id = sayPrefix + ch.Label
	case !strings.HasPrefix(id, sayPrefix) && !strings.HasPrefix(id, choicePrefix):
		id = choicePrefix + id
	}
	return truncateUTF8Bytes(id, callbackMaxBytes)
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	n := 0
	for i := range s {
		if i > maxBytes {
			return s[:n]
		}
		n = i
	}
	return s[:n]
}

// React sets or clears (when emoji is empty) a reaction emoji on messageID at address.
func (c *Channel) React(ctx context.Context, address, messageID, emoji string) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	msgID, err := parseMessageID(messageID)
	if err != nil {
		return forGood(err)
	}
	var reactions []telego.ReactionType
	if emoji != "" {
		reactions = []telego.ReactionType{tu.ReactionEmoji(emoji)}
	}
	err = c.bot.SetMessageReaction(ctx, &telego.SetMessageReactionParams{
		ChatID:    tu.ID(chatID),
		MessageID: msgID,
		Reaction:  reactions,
	})
	return classifySendErr(err)
}

// Edit replaces the text of messageID at address with Markdown text.
func (c *Channel) Edit(ctx context.Context, address, messageID, text string) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	msgID, err := parseMessageID(messageID)
	if err != nil {
		return forGood(err)
	}
	shown, cut := fit(hardBreaks(formatRichMarkdown(text)), richLimit, textCut)
	_, err = c.bot.EditMessageText(ctx, &telego.EditMessageTextParams{
		ChatID:      tu.ID(chatID),
		MessageID:   msgID,
		RichMessage: &telego.InputRichMessage{Markdown: shown + cut},
	})
	if err == nil || badRequest(err, "message is not modified") {
		return nil
	}
	return classifySendErr(err)
}

// Pin pins or unpins messageID at address silently.
func (c *Channel) Pin(ctx context.Context, address, messageID string, unpin bool) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	msgID, err := parseMessageID(messageID)
	if err != nil {
		return forGood(err)
	}
	if unpin {
		err = c.bot.UnpinChatMessage(ctx, &telego.UnpinChatMessageParams{
			ChatID:    tu.ID(chatID),
			MessageID: msgID,
		})
	} else {
		err = c.bot.PinChatMessage(ctx, &telego.PinChatMessageParams{
			ChatID:              tu.ID(chatID),
			MessageID:           msgID,
			DisableNotification: true,
		})
	}
	return classifySendErr(err)
}

// Delete removes messageID at address.
func (c *Channel) Delete(ctx context.Context, address, messageID string) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	msgID, err := parseMessageID(messageID)
	if err != nil {
		return forGood(err)
	}
	err = c.bot.DeleteMessage(ctx, &telego.DeleteMessageParams{
		ChatID:    tu.ID(chatID),
		MessageID: msgID,
	})
	return classifySendErr(err)
}

// SendPoll posts a native poll to address and returns the sent message ID.
func (c *Channel) SendPoll(ctx context.Context, address string, poll channel.Poll) (string, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return "", forGood(err)
	}
	if poll.Question == "" || len(poll.Options) == 0 {
		return "", forGood(errors.New("poll question and options are required"))
	}
	var rp *telego.ReplyParameters
	if err := applyReplyParams(poll.ReplyTo, "", &rp); err != nil {
		return "", forGood(err)
	}
	options := make([]telego.InputPollOption, 0, len(poll.Options))
	for _, opt := range poll.Options {
		options = append(options, telego.InputPollOption{Text: opt})
	}
	anon := poll.Anonymous
	c.clearCompaction(ctx, chatID)
	sent, err := c.bot.SendPoll(ctx, &telego.SendPollParams{
		ChatID:                tu.ID(chatID),
		MessageThreadID:       threadID,
		Question:              poll.Question,
		Options:               options,
		IsAnonymous:           &anon,
		AllowsMultipleAnswers: poll.Multiple,
		ReplyParameters:       rp,
	})
	if err != nil {
		return "", classifySendErr(err)
	}
	return strconv.Itoa(sent.MessageID), nil
}

// SendAction broadcasts a chat action (e.g. typing, upload_photo) to address.
func (c *Channel) SendAction(ctx context.Context, address, action string) error {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	if action == "" {
		return forGood(errors.New("chat action is required"))
	}
	err = c.bot.SendChatAction(ctx, &telego.SendChatActionParams{
		ChatID:          tu.ID(chatID),
		MessageThreadID: threadID,
		Action:          action,
	})
	return classifySendErr(err)
}

// StickerSet fetches the stickers belonging to the named Telegram sticker set.
func (c *Channel) StickerSet(ctx context.Context, name string) ([]channel.Sticker, error) {
	if name == "" {
		return nil, forGood(errors.New("sticker set name is required"))
	}
	set, err := c.bot.GetStickerSet(ctx, &telego.GetStickerSetParams{Name: name})
	if err != nil {
		return nil, classifySendErr(err)
	}
	out := make([]channel.Sticker, 0, len(set.Stickers))
	for _, s := range set.Stickers {
		out = append(out, channel.Sticker{
			FileID:   s.FileID,
			Emoji:    s.Emoji,
			SetName:  set.Name,
			Animated: s.IsAnimated,
			Video:    s.IsVideo,
		})
	}
	return out, nil
}

// SendSticker sends a sticker by fileID to address and returns the sent message ID.
func (c *Channel) SendSticker(ctx context.Context, address, fileID, replyTo string) (string, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return "", forGood(err)
	}
	if fileID == "" {
		return "", forGood(errors.New("sticker file_id is required"))
	}
	var rp *telego.ReplyParameters
	if err := applyReplyParams(replyTo, "", &rp); err != nil {
		return "", forGood(err)
	}
	c.clearCompaction(ctx, chatID)
	sent, err := c.bot.SendSticker(ctx, &telego.SendStickerParams{
		ChatID:          tu.ID(chatID),
		MessageThreadID: threadID,
		Sticker:         tu.FileFromID(fileID),
		ReplyParameters: rp,
	})
	if err != nil {
		return "", classifySendErr(err)
	}
	return strconv.Itoa(sent.MessageID), nil
}

// SendAnimation sends a GIF/animation by fileID or uploaded Attachment and returns the sent message ID.
func (c *Channel) SendAnimation(ctx context.Context, address string, anim channel.Attachment, fileID, caption, replyTo string) (string, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return "", forGood(err)
	}
	var rp *telego.ReplyParameters
	if err := applyReplyParams(replyTo, "", &rp); err != nil {
		return "", forGood(err)
	}
	var file telego.InputFile
	switch {
	case fileID != "":
		file = tu.FileFromID(fileID)
	case len(anim.Data) > 0:
		name := anim.Name
		if name == "" {
			name = "animation.gif"
		}
		file = tu.File(namedReader{Reader: bytes.NewReader(anim.Data), name: name})
	default:
		return "", forGood(errors.New("animation file_id or data is required"))
	}
	c.clearCompaction(ctx, chatID)
	sent, err := c.bot.SendAnimation(ctx, &telego.SendAnimationParams{
		ChatID:          tu.ID(chatID),
		MessageThreadID: threadID,
		Animation:       file,
		Caption:         truncateCaption(caption),
		ReplyParameters: rp,
	})
	if err != nil {
		return "", classifySendErr(err)
	}
	return strconv.Itoa(sent.MessageID), nil
}
