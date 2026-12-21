package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Approvals = (*Channel)(nil)

const (
	approvalPrefix  = "ap:"
	approvalApprove = "1"
	approvalReject  = "0"
)

// SendApproval posts a confirmation card for card to the chat whose decimal identifier is address, in as many rich
// messages as its text needs, with Approve and Reject inline buttons under the last one, and returns that message's
// identifier.
func (c *Channel) SendApproval(ctx context.Context, address string, card channel.ApprovalCard) (string, error) {
	chatID, err := chat(address)
	if err != nil {
		return "", err
	}
	sent, err := c.send(ctx, chatID, approvalCard(card), &telego.InlineKeyboardMarkup{
		InlineKeyboard: [][]telego.InlineKeyboardButton{{
			{Text: "Approve", CallbackData: approvalData(card.ID, approvalApprove)},
			{Text: "Reject", CallbackData: approvalData(card.ID, approvalReject)},
		}},
	})
	if err != nil {
		return "", err
	}
	return strconv.Itoa(sent.MessageID), nil
}

// approvalData returns the callback data of the button of choice, approvalApprove or approvalReject, on the card id.
func approvalData(id, choice string) string {
	return approvalPrefix + id + ":" + choice
}

// approvalCard returns the rich messages of card, built as blocks so that Telegram parses nothing of it: a paragraph
// of the tool's name bold and its description on the next line, the description cut as a long text is, each further
// part a paragraph in a message of its own; then its arguments cut as a long text is, each part a pre-formatted block
// of JSON in a message of its own, the first beside the last paragraph in the room that paragraph leaves.
func approvalCard(card channel.ApprovalCard) []telego.InputRichMessage {
	var text telego.RichText = &telego.RichTextBold{Type: telego.TextTypeBold, Text: plain(card.Tool)}
	used := len(units(card.Tool))
	var rest []string
	if card.Description != "" {
		description := units(card.Description)
		end := cutAt(description, 0, richLimit-used-1)
		text = &telego.RichTextList{text, plain("\n" + decode(description[:end]))}
		used += 1 + end
		rest = cutText(decode(description[end:]))
	}
	messages := make([]telego.InputRichMessage, 0, 1+len(rest))
	for _, part := range rest {
		messages = append(messages, paragraph(text))
		text, used = plain(part), len(units(part))
	}
	last := paragraph(text)
	arguments := units(card.Arguments)
	if room := richLimit - used; room > 0 && len(arguments) > 0 {
		end := cutAt(arguments, 0, room)
		last.Blocks = append(last.Blocks, preformatted(decode(arguments[:end])))
		arguments = arguments[end:]
	}
	messages = append(messages, last)
	for _, part := range cutText(decode(arguments)) {
		messages = append(messages, telego.InputRichMessage{Blocks: []telego.InputRichBlock{preformatted(part)}})
	}
	return messages
}

// paragraph returns the rich message of one paragraph of text.
func paragraph(text telego.RichText) telego.InputRichMessage {
	return telego.InputRichMessage{Blocks: []telego.InputRichBlock{&telego.InputRichBlockParagraph{Type: telego.BlockTypeParagraph, Text: text}}}
}

// preformatted returns the pre-formatted block of JSON of part.
func preformatted(part string) *telego.InputRichBlockPreformatted {
	return &telego.InputRichBlockPreformatted{Type: telego.BlockTypePreformatted, Text: plain(part), Language: "json"}
}

// plain returns s as plain rich text.
func plain(s string) *telego.RichTextPlain {
	text := telego.RichTextPlain(s)
	return &text
}

// ResolveApproval removes the inline keyboard from messageID at address. It treats Telegram's "message is not modified"
// response as nil so repeated resolutions after a restart succeed idempotently.
func (c *Channel) ResolveApproval(ctx context.Context, address, messageID string) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	msgID, err := strconv.Atoi(messageID)
	if err != nil {
		return fmt.Errorf("message identifier %q is not a number: %w", messageID, err)
	}
	_, err = c.bot.EditMessageReplyMarkup(ctx, &telego.EditMessageReplyMarkupParams{
		ChatID:      telego.ChatID{ID: chatID},
		MessageID:   msgID,
		ReplyMarkup: &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{}},
	})
	if err == nil || badRequest(err, "message is not modified") {
		return nil
	}
	return err
}

// parseApprovalData returns the card and the choice of the callback data of an approval button.
func parseApprovalData(data string) (id string, approved, ok bool) {
	rest, found := strings.CutPrefix(data, approvalPrefix)
	if !found {
		return "", false, false
	}
	i := strings.LastIndexByte(rest, ':')
	if i <= 0 {
		return "", false, false
	}
	id = rest[:i]
	switch rest[i+1:] {
	case approvalApprove:
		return id, true, true
	case approvalReject:
		return id, false, true
	default:
		return "", false, false
	}
}
