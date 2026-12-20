package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Approvals = (*Channel)(nil)

const (
	approvalPrefix  = "ap:"
	approvalApprove = "1"
	approvalReject  = "0"
)

// SendApproval posts a confirmation card for card to the chat whose decimal identifier is address, in as many messages
// as its text needs, with Approve and Reject inline buttons under the last one, and returns that message's identifier.
func (c *Channel) SendApproval(ctx context.Context, address string, card channel.ApprovalCard) (string, error) {
	chatID, err := chat(address)
	if err != nil {
		return "", err
	}
	parts := split(approvalCard(card), messageLimit)
	var sent *telego.Message
	for i, part := range parts {
		params := &telego.SendMessageParams{
			ChatID:   telego.ChatID{ID: chatID},
			Text:     part.Text,
			Entities: part.Entities,
		}
		if i == len(parts)-1 {
			params.ReplyMarkup = &telego.InlineKeyboardMarkup{
				InlineKeyboard: [][]telego.InlineKeyboardButton{{
					{Text: "Approve", CallbackData: approvalData(card.ID, approvalApprove)},
					{Text: "Reject", CallbackData: approvalData(card.ID, approvalReject)},
				}},
			}
		}
		if sent, err = c.bot.SendMessage(ctx, params); err != nil {
			return "", err
		}
	}
	return strconv.Itoa(sent.MessageID), nil
}

// approvalData returns the callback data of the button of choice, approvalApprove or approvalReject, on the card id.
func approvalData(id, choice string) string {
	return approvalPrefix + id + ":" + choice
}

func approvalCard(card channel.ApprovalCard) formatted {
	var b strings.Builder
	var entities []telego.MessageEntity
	writeEntity := func(kind, language, text string) {
		entities = append(entities, telego.MessageEntity{
			Type:     kind,
			Offset:   utf16Len(b.String()),
			Length:   utf16Len(text),
			Language: language,
		})
		b.WriteString(text)
	}
	writeEntity(telego.EntityTypeBold, "", card.Tool)
	if card.Description != "" {
		b.WriteByte('\n')
		b.WriteString(card.Description)
	}
	if card.Arguments != "" {
		b.WriteString("\n\n")
		writeEntity(telego.EntityTypePre, "json", card.Arguments)
	}
	return formatted{Text: b.String(), Entities: entities}
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// ResolveApproval removes the inline keyboard from messageID at address. It treats Telegram's "message is not modified"
// response as nil so repeated resolutions after a restart succeed idempotently.
func (c *Channel) ResolveApproval(ctx context.Context, address, messageID string, _ channel.ApprovalStatus) error {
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
	if err == nil || notModified(err) {
		return nil
	}
	return err
}

func notModified(err error) bool {
	var apiErr *ta.Error
	return errors.As(err, &apiErr) &&
		apiErr.ErrorCode == http.StatusBadRequest &&
		strings.Contains(strings.ToLower(apiErr.Description), "message is not modified")
}

func tooOld(err error) bool {
	var apiErr *ta.Error
	return errors.As(err, &apiErr) &&
		apiErr.ErrorCode == http.StatusBadRequest &&
		strings.Contains(strings.ToLower(apiErr.Description), "query is too old")
}

// takeCallback handles one callback query update: valid approval button presses and choice button presses in private
// chats are handed to accept and acknowledged only after accept returns nil, a refusal of the acknowledgement as too
// old counting as success; all other callback queries are ignored.
func (c *Channel) takeCallback(ctx context.Context, updateID int, cq *telego.CallbackQuery, accept func(context.Context, channel.Inbound) error) error {
	if cq.Message == nil || cq.From.ID == 0 || cq.Message.GetChat().Type != telego.ChatTypePrivate {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	in := channel.Inbound{
		ID:      strconv.Itoa(updateID),
		Sender:  strconv.FormatInt(cq.From.ID, 10),
		Address: strconv.FormatInt(cq.Message.GetChat().ID, 10),
	}
	if choice, ok := strings.CutPrefix(cq.Data, choicePrefix); ok {
		in.Choice = &channel.ChoicePress{ID: choice}
	} else {
		id, approved, ok := parseApprovalData(cq.Data)
		if !ok {
			c.log.Info("update ignored", "update_id", updateID)
			return nil
		}
		in.Approval = &channel.ApprovalPress{ID: id, Approved: approved}
	}
	if err := accept(ctx, in); err != nil {
		return err
	}
	err := c.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{
		CallbackQueryID: cq.ID,
	})
	if err == nil || tooOld(err) {
		return nil
	}
	return err
}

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
