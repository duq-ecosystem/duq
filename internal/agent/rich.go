package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	chatActionTool        = "chat_action"
	chatActionDescription = "Perform expressive chat actions in the active conversation: react to a message, send a targeted or quoted reply with optional inline choice buttons, edit/pin/unpin/delete a message, create a native poll, send a typing/upload status indicator, inspect a sticker set, or send a sticker or GIF animation."
	maxStickersListed     = 50
	minPollOptions        = 2
	maxPollOptions        = 10
)

type richTargetKey struct{}

type richTarget struct {
	address     string
	isOwner     bool
	rich        channel.RichActions
	sticker     channel.StickerSender
	reply       channel.ReplySender
	deleter     channel.MessageDeleter
	allowTarget func(ctx context.Context, addr string) (string, error)
}

func withRichTarget(ctx context.Context, ch channel.Channel, address string, isOwner bool, allowTarget func(context.Context, string) (string, error)) context.Context {
	t := richTarget{address: address, isOwner: isOwner, allowTarget: allowTarget}
	if r, ok := ch.(channel.RichActions); ok {
		t.rich = r
	}
	if s, ok := ch.(channel.StickerSender); ok {
		t.sticker = s
	}
	if rp, ok := ch.(channel.ReplySender); ok {
		t.reply = rp
	}
	if d, ok := ch.(channel.MessageDeleter); ok {
		t.deleter = d
	}
	if t.rich == nil && t.sticker == nil && t.reply == nil && t.deleter == nil {
		return ctx
	}
	return context.WithValue(ctx, richTargetKey{}, t)
}

type chatActionArgs struct {
	Action     string   `json:"action" jsonschema:"Action to perform: react, reply, edit, pin, unpin, delete, poll, chat_action, sticker_set, sticker, or animation"`
	Address    string   `json:"address,omitempty" jsonschema:"Optional target chat/topic address (allowed ONLY on owner turns for allowlisted chats; omit to target the active conversation)"`
	MessageID  string   `json:"message_id,omitempty" jsonschema:"Target platform message_id (for react, edit, pin, unpin, delete)"`
	Emoji      string   `json:"emoji,omitempty" jsonschema:"Reaction emoji (for react; omit or empty to clear reaction)"`
	Text       string   `json:"text,omitempty" jsonschema:"Markdown text (for reply or edit)"`
	ReplyTo    string   `json:"reply_to,omitempty" jsonschema:"Optional platform message_id to reply to (for reply, poll, sticker, animation)"`
	Quote      string   `json:"quote,omitempty" jsonschema:"Optional exact quote excerpt from the replied-to message (for reply)"`
	Effect     string   `json:"effect,omitempty" jsonschema:"Optional platform message effect ID (for reply)"`
	Choices    []string `json:"choices,omitempty" jsonschema:"Optional inline choice buttons as 'label' or 'id=label' (for reply)"`
	Question   string   `json:"question,omitempty" jsonschema:"Poll question (for poll)"`
	Options    []string `json:"options,omitempty" jsonschema:"2 to 10 poll option labels (for poll)"`
	Anonymous  bool     `json:"anonymous,omitempty" jsonschema:"Whether poll votes are anonymous (for poll)"`
	Multiple   bool     `json:"multiple,omitempty" jsonschema:"Allow multiple answers (for poll)"`
	Status     string   `json:"status,omitempty" jsonschema:"Chat status indicator: typing, upload_photo, choose_sticker, record_voice, upload_document (for chat_action)"`
	SetName    string   `json:"set_name,omitempty" jsonschema:"Sticker set short name (for sticker_set)"`
	FileID     string   `json:"file_id,omitempty" jsonschema:"Platform file_id (for sticker or animation)"`
	Filename   string   `json:"filename,omitempty" jsonschema:"File name for uploaded animation when data_base64 is used"`
	DataBase64 string   `json:"data_base64,omitempty" jsonschema:"Base64-encoded GIF/MP4 animation bytes (for animation without file_id)"`
	Caption    string   `json:"caption,omitempty" jsonschema:"Optional caption (for animation)"`
}

// NewChatAction returns the built-in chat_action tool (Consequences: false) bounded by maxMediaBytes.
func NewChatAction(maxMediaBytes int) (tools.Tool, error) {
	if maxMediaBytes <= 0 {
		return tools.Tool{}, errors.New("agent: chat_action maxMediaBytes must be above zero")
	}
	schema, err := toolschema.For[chatActionArgs]()
	if err != nil {
		return tools.Tool{}, err
	}
	ca := chatAction{maxMediaBytes: maxMediaBytes, schema: schema}
	return tools.Tool{
		Name:        chatActionTool,
		Description: chatActionDescription,
		InputSchema: schema,
		Call:        ca.call,
	}, nil
}

type chatAction struct {
	maxMediaBytes int
	schema        json.RawMessage
}

func richErr(msg string) tools.Result {
	return tools.Result{Content: chatActionTool + ": " + msg, IsError: true}
}

func (c chatAction) call(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
	reason, err := toolschema.Check(c.schema, raw)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return richErr(reason), nil
	}
	var args chatActionArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return richErr(err.Error()), nil
	}
	target, ok := ctx.Value(richTargetKey{}).(richTarget)
	if !ok || target.address == "" {
		return richErr("the active channel does not support rich chat actions"), nil
	}
	if addr := strings.TrimSpace(args.Address); addr != "" && addr != target.address {
		if target.allowTarget == nil {
			return richErr("cross-chat address is not allowed for non-owner turns"), nil
		}
		resolved, err := target.allowTarget(ctx, addr)
		if err != nil {
			return richErr(err.Error()), nil
		}
		target.address = resolved
	}
	return c.dispatch(ctx, target, args), nil
}

func (c chatAction) dispatch(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if res, ok := c.dispatchMessageAction(ctx, target, args); ok {
		return res
	}
	switch args.Action {
	case "poll":
		return c.poll(ctx, target, args)
	case "chat_action":
		return c.sendAction(ctx, target, args)
	case "sticker_set":
		return c.stickerSet(ctx, target, args)
	case "sticker":
		return c.sendSticker(ctx, target, args)
	case "animation":
		return c.sendAnimation(ctx, target, args)
	default:
		return richErr(fmt.Sprintf("unsupported action %q", args.Action))
	}
}

func (c chatAction) dispatchMessageAction(ctx context.Context, target richTarget, args chatActionArgs) (tools.Result, bool) {
	switch args.Action {
	case "react":
		return c.react(ctx, target, args), true
	case "reply":
		return c.reply(ctx, target, args), true
	case "edit":
		return c.edit(ctx, target, args), true
	case "pin":
		return c.pin(ctx, target, args, false), true
	case "unpin":
		return c.pin(ctx, target, args, true), true
	case "delete":
		return c.deleteMsg(ctx, target, args), true
	default:
		return tools.Result{}, false
	}
}

func (chatAction) react(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.rich == nil {
		return richErr("the active channel does not support reactions")
	}
	msgID := strings.TrimSpace(args.MessageID)
	if msgID == "" {
		return richErr("message_id is required for react")
	}
	emoji := strings.TrimSpace(args.Emoji)
	if err := target.rich.React(ctx, target.address, msgID, emoji); err != nil {
		return richErr(err.Error())
	}
	if emoji == "" {
		return tools.Result{Content: "cleared reaction on message_id=" + msgID}
	}
	return tools.Result{Content: fmt.Sprintf("reacted %s on message_id=%s", emoji, msgID)}
}

func (chatAction) reply(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.reply == nil {
		return richErr("the active channel does not support targeted replies")
	}
	if strings.TrimSpace(args.Text) == "" {
		return richErr("text is required for reply")
	}
	replyTo := strings.TrimSpace(args.ReplyTo)
	if strings.TrimSpace(args.Quote) != "" && replyTo == "" {
		return richErr("quote requires reply_to")
	}
	choices, err := parseChoices(args.Choices)
	if err != nil {
		return richErr(err.Error())
	}
	msgID, err := target.reply.SendReply(ctx, target.address, channel.Reply{
		Text:    args.Text,
		ReplyTo: replyTo,
		Quote:   args.Quote,
		Choices: choices,
		Effect:  strings.TrimSpace(args.Effect),
	})
	if err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "sent reply message_id=" + msgID}
}

func parseChoices(raw []string) ([]channel.Choice, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]channel.Choice, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, errors.New("choice entries must not be empty")
		}
		id, label, hasEq := strings.Cut(item, "=")
		if !hasEq {
			out = append(out, channel.Choice{ID: channel.SayChoicePrefix + item, Label: item})
			continue
		}
		id = strings.TrimSpace(id)
		label = strings.TrimSpace(label)
		if label == "" {
			return nil, errors.New("choice label must not be empty")
		}
		if id == "" {
			id = channel.SayChoicePrefix + label
		} else if !strings.HasPrefix(id, channel.SayChoicePrefix) {
			id = channel.SayChoicePrefix + id
		}
		out = append(out, channel.Choice{ID: id, Label: label})
	}
	return out, nil
}

func (chatAction) edit(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if !target.isOwner {
		return richErr("edit is not allowed for non-owner turns")
	}
	if target.rich == nil {
		return richErr("the active channel does not support editing messages")
	}
	msgID := strings.TrimSpace(args.MessageID)
	if msgID == "" || strings.TrimSpace(args.Text) == "" {
		return richErr("message_id and text are required for edit")
	}
	if err := target.rich.Edit(ctx, target.address, msgID, args.Text); err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "edited message_id=" + msgID}
}

func (chatAction) pin(ctx context.Context, target richTarget, args chatActionArgs, unpin bool) tools.Result {
	if !target.isOwner {
		return richErr(args.Action + " is not allowed for non-owner turns")
	}
	if target.rich == nil {
		return richErr("the active channel does not support pinning messages")
	}
	msgID := strings.TrimSpace(args.MessageID)
	if msgID == "" {
		return richErr("message_id is required for " + args.Action)
	}
	if err := target.rich.Pin(ctx, target.address, msgID, unpin); err != nil {
		return richErr(err.Error())
	}
	if unpin {
		return tools.Result{Content: "unpinned message_id=" + msgID}
	}
	return tools.Result{Content: "pinned message_id=" + msgID}
}

func (chatAction) deleteMsg(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if !target.isOwner {
		return richErr("delete is not allowed for non-owner turns")
	}
	if target.deleter == nil {
		return richErr("the active channel does not support deleting messages")
	}
	msgID := strings.TrimSpace(args.MessageID)
	if msgID == "" {
		return richErr("message_id is required for delete")
	}
	if err := target.deleter.Delete(ctx, target.address, msgID); err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "deleted message_id=" + msgID}
}

func (chatAction) poll(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.rich == nil {
		return richErr("the active channel does not support polls")
	}
	q := strings.TrimSpace(args.Question)
	if q == "" {
		return richErr("question is required for poll")
	}
	if len(args.Options) < minPollOptions || len(args.Options) > maxPollOptions {
		return richErr(fmt.Sprintf("poll requires between %d and %d options", minPollOptions, maxPollOptions))
	}
	opts := make([]string, 0, len(args.Options))
	for _, opt := range args.Options {
		opt = strings.TrimSpace(opt)
		if opt == "" {
			return richErr("poll options must not be empty")
		}
		opts = append(opts, opt)
	}
	msgID, err := target.rich.SendPoll(ctx, target.address, channel.Poll{
		Question:  q,
		Options:   opts,
		Anonymous: args.Anonymous,
		Multiple:  args.Multiple,
		ReplyTo:   strings.TrimSpace(args.ReplyTo),
	})
	if err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "sent poll message_id=" + msgID}
}

func (chatAction) sendAction(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.rich == nil {
		return richErr("the active channel does not support chat actions")
	}
	status := strings.TrimSpace(args.Status)
	if status == "" {
		return richErr("status is required for chat_action")
	}
	if err := target.rich.SendAction(ctx, target.address, status); err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "sent chat_action " + status}
}

type stickerListItem struct {
	FileID   string `json:"file_id"`
	Emoji    string `json:"emoji,omitempty"`
	Animated bool   `json:"animated,omitempty"`
	Video    bool   `json:"video,omitempty"`
}

func (chatAction) stickerSet(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.sticker == nil {
		return richErr("the active channel does not support stickers")
	}
	name := strings.TrimSpace(args.SetName)
	if name == "" {
		return richErr("set_name is required for sticker_set")
	}
	stickers, err := target.sticker.StickerSet(ctx, name)
	if err != nil {
		return richErr(err.Error())
	}
	shown := min(len(stickers), maxStickersListed)
	items := make([]stickerListItem, 0, shown)
	for _, s := range stickers[:shown] {
		items = append(items, stickerListItem{
			FileID:   s.FileID,
			Emoji:    s.Emoji,
			Animated: s.Animated,
			Video:    s.Video,
		})
	}
	encoded, err := json.Marshal(struct {
		SetName  string            `json:"set_name"`
		Total    int               `json:"total"`
		Stickers []stickerListItem `json:"stickers"`
	}{SetName: name, Total: len(stickers), Stickers: items})
	if err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: string(encoded)}
}

func (chatAction) sendSticker(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.sticker == nil {
		return richErr("the active channel does not support stickers")
	}
	fileID := strings.TrimSpace(args.FileID)
	if fileID == "" {
		return richErr("file_id is required for sticker")
	}
	msgID, err := target.sticker.SendSticker(ctx, target.address, fileID, strings.TrimSpace(args.ReplyTo))
	if err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "sent sticker message_id=" + msgID}
}

func (c chatAction) sendAnimation(ctx context.Context, target richTarget, args chatActionArgs) tools.Result {
	if target.sticker == nil {
		return richErr("the active channel does not support animations")
	}
	fileID := strings.TrimSpace(args.FileID)
	b64 := strings.TrimSpace(args.DataBase64)
	if (fileID != "") == (b64 != "") {
		return richErr("animation requires exactly one of file_id or data_base64")
	}
	var anim channel.Attachment
	if b64 != "" {
		var errMsg string
		anim, errMsg = decodeAnimationPayload(args.Filename, b64, c.maxMediaBytes)
		if errMsg != "" {
			return richErr(errMsg)
		}
	}
	msgID, err := target.sticker.SendAnimation(ctx, target.address, anim, fileID, args.Caption, strings.TrimSpace(args.ReplyTo))
	if err != nil {
		return richErr(err.Error())
	}
	return tools.Result{Content: "sent animation message_id=" + msgID}
}

func decodeAnimationPayload(rawFilename, b64 string, maxBytes int) (channel.Attachment, string) {
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return channel.Attachment{}, "invalid data_base64: " + err.Error()
	}
	if len(data) == 0 {
		return channel.Attachment{}, "animation data is empty"
	}
	if maxBytes > 0 && len(data) > maxBytes {
		return channel.Attachment{}, fmt.Sprintf("animation is too large (%d bytes; limit is %d bytes)", len(data), maxBytes)
	}
	name := filepath.Base(strings.TrimSpace(rawFilename))
	if name == "" || name == "." || name == "/" {
		return channel.Attachment{}, "filename is required when data_base64 is used"
	}
	return channel.Attachment{
		Name:     name,
		MimeType: resolveMime(name, "", false),
		Data:     data,
	}, ""
}
