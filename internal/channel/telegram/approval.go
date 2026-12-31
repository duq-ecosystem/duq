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

var _ channel.Approvals = (*Channel)(nil)

const (
	approvalPrefix  = "ap:"
	approvalApprove = "1"
	approvalReject  = "0"
)

// argumentsCut is the paragraph after the arguments of a card that do not fit it: how many of their characters it
// leaves out.
const argumentsCut = "\n\nArguments" + cutMark

// SendApproval posts a confirmation card for card to the chat or forum topic identified by address, one rich message
// with Approve and Reject inline buttons under it, and returns that message's identifier.
func (c *Channel) SendApproval(ctx context.Context, address string, card channel.ApprovalCard) (string, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return "", forGood(err)
	}
	sent, err := c.send(ctx, chatID, threadID, approvalCard(card), &telego.InlineKeyboardMarkup{
		InlineKeyboard: [][]telego.InlineKeyboardButton{{
			{Text: "Approve", CallbackData: approvalPrefix + card.ID + ":" + approvalApprove},
			{Text: "Reject", CallbackData: approvalPrefix + card.ID + ":" + approvalReject},
		}},
	})
	if err != nil {
		return "", classifySendErr(err)
	}
	return strconv.Itoa(sent.MessageID), nil
}

// approvalCard returns the one rich message of card: the tool's name with its description, then its arguments, each a
// fenced code block, of which Telegram parses nothing, and after them the text of the card, Markdown, which comes last
// so that nothing in it changes how the call is shown. The text has up to half of richLimit and the arguments the room
// that is left; what does not fit is cut as fit cuts it, followed by the mark of the cut.
func approvalCard(card channel.ApprovalCard) telego.InputRichMessage {
	heading := card.Tool
	if card.Description != "" {
		heading += "\n" + card.Description
	}
	call := fenced("", heading)
	text, cut := fit(hardBreaks(card.Text), richLimit/2, textCut)
	if cut != "" {
		if block := openBlock(units(text), len(units(text))); block.fence != "" {
			text += "\n" + block.fence
		}
		text += cut
	}
	if text != "" {
		text = "\n\n" + text
	}
	room := richLimit - len(units(call+"\n"+fenced("json", card.Arguments)+text)) + len(units(card.Arguments))
	arguments, cut := fit(card.Arguments, room, argumentsCut)
	return telego.InputRichMessage{Markdown: call + "\n" + fenced("json", arguments) + cut + text}
}

// fenced returns text as a fenced code block of the language, whose fence is longer than any run of backticks in text,
// so that no line of text closes it.
func fenced(language, text string) string {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + language + "\n" + text + "\n" + fence
}

// ResolveApproval removes the inline keyboard from messageID at address. It treats Telegram's "message is not modified"
// response as nil so repeated resolutions after a restart succeed idempotently.
func (c *Channel) ResolveApproval(ctx context.Context, address, messageID string) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	msgID, err := strconv.Atoi(messageID)
	if err != nil {
		return fmt.Errorf("message identifier %q is not a number: %w", messageID, err)
	}
	_, err = c.bot.EditMessageReplyMarkup(ctx, &telego.EditMessageReplyMarkupParams{
		ChatID:      tu.ID(chatID),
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
