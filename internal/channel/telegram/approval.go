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

// argumentsCut is the last paragraph of a card whose arguments do not fit it: how many of their characters it leaves out.
const argumentsCut = "Arguments" + cutMark

// SendApproval posts a confirmation card for card to the chat whose decimal identifier is address, one rich message
// with Approve and Reject inline buttons under it, and returns that message's identifier.
func (c *Channel) SendApproval(ctx context.Context, address string, card channel.ApprovalCard) (string, error) {
	chatID, err := chat(address)
	if err != nil {
		return "", err
	}
	sent, err := c.send(ctx, chatID, approvalCard(card), &telego.InlineKeyboardMarkup{
		InlineKeyboard: [][]telego.InlineKeyboardButton{{
			{Text: "Approve", CallbackData: approvalPrefix + card.ID + ":" + approvalApprove},
			{Text: "Reject", CallbackData: approvalPrefix + card.ID + ":" + approvalReject},
		}},
	})
	if err != nil {
		return "", err
	}
	return strconv.Itoa(sent.MessageID), nil
}

// approvalCard returns the one rich message of card, built as blocks so that Telegram parses nothing of it: a
// paragraph of the tool's name bold and its description on the next line, then its arguments, a pre-formatted block of
// JSON. Arguments that the paragraph leaves no room for within richLimit are shown as fit cuts them to that room, and
// a last paragraph is the mark of the cut.
func approvalCard(card channel.ApprovalCard) telego.InputRichMessage {
	var text telego.RichText = &telego.RichTextBold{Type: telego.TextTypeBold, Text: plain(card.Tool)}
	heading := card.Tool
	if card.Description != "" {
		text = &telego.RichTextList{text, plain("\n" + card.Description)}
		heading += "\n" + card.Description
	}
	shown, cut := fit(card.Arguments, richLimit-len(units(heading)), argumentsCut)
	arguments := &telego.InputRichBlockPreformatted{Type: telego.BlockTypePreformatted, Text: plain(shown), Language: "json"}
	blocks := []telego.InputRichBlock{paragraph(text), arguments}
	if cut != "" {
		blocks = append(blocks, paragraph(plain(cut)))
	}
	return telego.InputRichMessage{Blocks: blocks}
}

// paragraph returns the block of one paragraph of text.
func paragraph(text telego.RichText) *telego.InputRichBlockParagraph {
	return &telego.InputRichBlockParagraph{Type: telego.BlockTypeParagraph, Text: text}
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

// parseApprovalData returns the card and the choice of the callback data of an approval button; an identifier of a
// card holds no colon.
func parseApprovalData(data string) (id string, approved, ok bool) {
	rest, prefixed := strings.CutPrefix(data, approvalPrefix)
	id, choice, cut := strings.Cut(rest, ":")
	ok = prefixed && cut && id != "" && (choice == approvalApprove || choice == approvalReject)
	return id, choice == approvalApprove, ok
}
