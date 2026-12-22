package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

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
const argumentsCut = "Arguments cut to fit one message; characters not shown: %d"

// SendApproval posts a confirmation card for card to the chat whose decimal identifier is address, one rich message
// with Approve and Reject inline buttons under it, and returns that message's identifier.
func (c *Channel) SendApproval(ctx context.Context, address string, card channel.ApprovalCard) (string, error) {
	chatID, err := chat(address)
	if err != nil {
		return "", err
	}
	sent, err := c.send(ctx, chatID, []telego.InputRichMessage{approvalCard(card)}, &telego.InlineKeyboardMarkup{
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
// JSON. Arguments that the paragraph leaves no room for within richLimit are shown up to that room, never cut inside
// a surrogate pair, and a last paragraph, whose own room is taken first, says how many characters are not shown.
func approvalCard(card channel.ApprovalCard) telego.InputRichMessage {
	var text telego.RichText = &telego.RichTextBold{Type: telego.TextTypeBold, Text: plain(card.Tool)}
	heading := card.Tool
	if card.Description != "" {
		text = &telego.RichTextList{text, plain("\n" + card.Description)}
		heading += "\n" + card.Description
	}
	arguments := units(card.Arguments)
	shown, blocks := arguments, []telego.InputRichBlock{paragraph(text), nil}
	if room := richLimit - len(units(heading)); len(arguments) > room {
		shown = arguments[:whole(arguments, max(room-len(fmt.Sprintf(argumentsCut, len(arguments))), 0))]
		blocks = append(blocks, paragraph(plain(fmt.Sprintf(argumentsCut, len(utf16.Decode(arguments[len(shown):]))))))
	}
	blocks[1] = &telego.InputRichBlockPreformatted{Type: telego.BlockTypePreformatted, Text: plain(decode(shown)), Language: "json"}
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
