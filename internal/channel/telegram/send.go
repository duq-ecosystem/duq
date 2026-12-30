package telegram

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// richLimit is the most characters the Bot API accepts in the text of one rich message, the first of its rich message
// limits (https://core.telegram.org/bots/api#rich-message-limits), counted in UTF-16 code units, which are never fewer
// than the characters.
const richLimit = 32768

// Send posts the message part of text, Markdown, to the chat whose decimal identifier is address, as Telegram renders
// it, and reports whether text has a later message. The text is cut anew on every call: the cut is a function of the
// text alone. An address that is no chat, a part that is not a message of the text, and an answer of Telegram with a
// status from 400 to 499 other than 429, the statuses of a request that will never be taken, are channel.ErrRefused,
// and nothing is posted; any other error is a message that did not arrive.
func (c *Channel) Send(ctx context.Context, address, text string, part int) (bool, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return false, forGood(err)
	}
	messages := markdown(text)
	if part < 0 || part >= len(messages) {
		return false, forGood(fmt.Errorf("part %d is not a message of a text of %d", part, len(messages)))
	}
	_, err = c.send(ctx, chatID, threadID, messages[part], nil)
	if code := apiError(err).ErrorCode; code >= http.StatusBadRequest && code < http.StatusInternalServerError && code != http.StatusTooManyRequests {
		err = forGood(err)
	}
	return part+1 < len(messages), err
}

// SendVoice sends synthesized OGG/Opus voice bytes to the chat whose decimal identifier is address.
func (c *Channel) SendVoice(ctx context.Context, address string, oggBytes []byte) error {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	c.clearCompaction(ctx, chatID)
	_, err = c.bot.SendVoice(ctx, &telego.SendVoiceParams{
		ChatID:          telego.ChatID{ID: chatID},
		MessageThreadID: threadID,
		Voice:           telego.InputFile{File: namedReader{Reader: bytes.NewReader(oggBytes), name: "voice.ogg"}},
		Duration:        oggDurationSeconds(oggBytes),
	})
	return classifySendErr(err)
}

// oggDurationSeconds computes the rounded duration in seconds from an Ogg/Opus stream's granule positions.
func oggDurationSeconds(b []byte) int {
	var preSkip uint16
	if off := bytes.Index(b, []byte("OpusHead")); off >= 0 && off+12 <= len(b) {
		preSkip = binary.LittleEndian.Uint16(b[off+10 : off+12])
	}
	var lastGranule uint64
	for i := 0; i+27 <= len(b); {
		if !bytes.Equal(b[i:i+4], []byte("OggS")) {
			break
		}
		granule := binary.LittleEndian.Uint64(b[i+6 : i+14])
		if granule != ^uint64(0) && granule > 0 {
			lastGranule = granule
		}
		nSegs := int(b[i+26])
		segEnd := i + 27 + nSegs
		if segEnd > len(b) {
			break
		}
		bodyLen := 0
		for _, s := range b[i+27 : segEnd] {
			bodyLen += int(s)
		}
		i = segEnd + bodyLen
	}
	if lastGranule <= uint64(preSkip) {
		return 0
	}
	samples := lastGranule - uint64(preSkip)
	return max(1, int((samples+24000)/48000))
}

// captionLimit is the maximum UTF-16 code units Telegram accepts in a media caption.
const captionLimit = 1024

var _ channel.MediaOptionSender = (*Channel)(nil)

// SendPhoto sends an image to the chat whose decimal identifier is address with an optional caption.
func (c *Channel) SendPhoto(ctx context.Context, address string, photo channel.Attachment, caption string) error {
	return c.SendPhotoOptions(ctx, address, photo, channel.PhotoOptions{Caption: caption})
}

// SendPhotoOptions sends an image to address with optional caption, spoiler, and reply parameters.
func (c *Channel) SendPhotoOptions(ctx context.Context, address string, photo channel.Attachment, opts channel.PhotoOptions) error {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	var rp *telego.ReplyParameters
	if err := applyReplyParams(opts.ReplyTo, "", &rp); err != nil {
		return forGood(err)
	}
	name := photo.Name
	if name == "" {
		name = "photo.jpg"
	}
	c.clearCompaction(ctx, chatID)
	_, err = c.bot.SendPhoto(ctx, &telego.SendPhotoParams{
		ChatID:          telego.ChatID{ID: chatID},
		MessageThreadID: threadID,
		Photo:           telego.InputFile{File: namedReader{Reader: bytes.NewReader(photo.Data), name: name}},
		Caption:         truncateCaption(opts.Caption),
		HasSpoiler:      opts.Spoiler,
		ReplyParameters: rp,
	})
	return classifySendErr(err)
}

// SendDocument sends a file to the chat whose decimal identifier is address with an optional caption.
func (c *Channel) SendDocument(ctx context.Context, address string, doc channel.Attachment, caption string) error {
	return c.SendDocumentOptions(ctx, address, doc, channel.DocumentOptions{Caption: caption})
}

// SendDocumentOptions sends a file to address with optional caption and reply parameters.
func (c *Channel) SendDocumentOptions(ctx context.Context, address string, doc channel.Attachment, opts channel.DocumentOptions) error {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	var rp *telego.ReplyParameters
	if err := applyReplyParams(opts.ReplyTo, "", &rp); err != nil {
		return forGood(err)
	}
	name := doc.Name
	if name == "" {
		name = "file"
	}
	c.clearCompaction(ctx, chatID)
	_, err = c.bot.SendDocument(ctx, &telego.SendDocumentParams{
		ChatID:          telego.ChatID{ID: chatID},
		MessageThreadID: threadID,
		Document:        telego.InputFile{File: namedReader{Reader: bytes.NewReader(doc.Data), name: name}},
		Caption:         truncateCaption(opts.Caption),
		ReplyParameters: rp,
	})
	return classifySendErr(err)
}

func parseMessageID(messageID string) (int, error) {
	msgID, err := strconv.Atoi(messageID)
	if err != nil || msgID <= 0 {
		if err == nil {
			err = errors.New("must be positive")
		}
		return 0, fmt.Errorf("message identifier %q is not a positive message ID: %w", messageID, err)
	}
	return msgID, nil
}

func applyReplyParams(replyTo, quote string, dst **telego.ReplyParameters) error {
	if replyTo == "" {
		return nil
	}
	msgID, err := parseMessageID(replyTo)
	if err != nil {
		return err
	}
	*dst = &telego.ReplyParameters{
		MessageID:                msgID,
		Quote:                    truncateQuote(quote),
		AllowSendingWithoutReply: true,
	}
	return nil
}

func truncateQuote(quote string) string {
	if quote == "" {
		return ""
	}
	u := units(quote)
	if len(u) <= captionLimit {
		return quote
	}
	return decode(u[:whole(u, captionLimit)])
}

func classifySendErr(err error) error {
	if code := apiError(err).ErrorCode; code >= http.StatusBadRequest && code < http.StatusInternalServerError && code != http.StatusTooManyRequests {
		return forGood(err)
	}
	return err
}

func truncateCaption(caption string) string {
	u := units(caption)
	if len(u) <= captionLimit {
		return caption
	}
	return decode(u[:captionLimit-1]) + "…"
}

type namedReader struct {
	*bytes.Reader
	name string
}

func (r namedReader) Name() string { return r.name }

var _ ta.NamedReader = namedReader{}

// forGood returns err, the error of a message that will never be taken, as channel.ErrRefused.
func forGood(err error) error {
	return fmt.Errorf("%w: %w", channel.ErrRefused, err)
}

// send sends message to the chat with markup under it, and returns it as sent. A rich message is what completes a
// rich draft (https://core.telegram.org/bots/api#sendrichmessagedraft), so the last draft of a turn gives way to it.
func (c *Channel) send(ctx context.Context, chatID int64, threadID int, message telego.InputRichMessage, markup telego.ReplyMarkup) (*telego.Message, error) {
	c.clearCompaction(ctx, chatID)
	return c.bot.SendRichMessage(ctx, &telego.SendRichMessageParams{
		ChatID:          telego.ChatID{ID: chatID},
		MessageThreadID: threadID,
		RichMessage:     message,
		ReplyMarkup:     markup,
	})
}

// markdown returns the rich messages of text, Markdown that Telegram renders: expandable quotes formatted, line
// breaks made hard, then cut.
func markdown(text string) []telego.InputRichMessage {
	parts := cutMarkdown(hardBreaks(formatRichMarkdown(text)))
	messages := make([]telego.InputRichMessage, len(parts))
	for i, part := range parts {
		messages[i] = telego.InputRichMessage{Markdown: part}
	}
	return messages
}

const (
	expandableOpen  = "<blockquote expandable>"
	expandableClose = "</blockquote>"
)

// formatRichMarkdown converts raw newlines inside <blockquote expandable>...</blockquote> blocks outside fenced code
// blocks and inline code spans to <br>, because Telegram Rich Markdown does not parse Markdown inside expandable
// blockquotes and collapses raw newlines into spaces.
func formatRichMarkdown(text string) string {
	if !strings.Contains(text, expandableOpen) {
		return text
	}
	var out strings.Builder
	var code fences
	lineStart := 0
	for pos := 0; pos < len(text); {
		lineEnd := nextLineEnd(text, pos)
		if pos == lineStart && code.take(text[lineStart:lineEnd]) {
			next := nextLineStart(text, lineEnd)
			out.WriteString(text[pos:next])
			pos, lineStart = next, next
			continue
		}
		rewritten, nextPos, nextLineStartIdx, nextCode, ok := rewriteExpandableAt(text, pos, lineEnd, lineStart, code)
		if !ok {
			next := nextLineStart(text, lineEnd)
			out.WriteString(text[pos:next])
			pos, lineStart = next, next
			continue
		}
		out.WriteString(rewritten)
		code = nextCode
		pos = nextPos
		lineStart = nextLineStartIdx
	}
	return out.String()
}

func rewriteExpandableAt(text string, pos, lineEnd, lineStart int, code fences) (out string, nextPos, nextLineStart int, nextCode fences, ok bool) {
	openRel := strings.Index(text[pos:lineEnd], expandableOpen)
	if openRel < 0 || strings.Count(text[lineStart:pos+openRel], "`")%2 != 0 {
		return "", 0, 0, code, false
	}
	bodyStart := pos + openRel + len(expandableOpen)
	closeIdx, afterCode, afterLineStart, found := findExpandableClose(text, bodyStart, lineEnd, lineStart, code)
	if !found {
		return "", 0, 0, code, false
	}
	body := formatExpandableBody(text[bodyStart:closeIdx])
	return text[pos:bodyStart] + body + expandableClose, closeIdx + len(expandableClose), afterLineStart, afterCode, true
}

func findExpandableClose(text string, bodyStart, lineEnd, lineStart int, code fences) (closeIdx int, afterCode fences, afterLineStart int, ok bool) {
	if rel := strings.Index(text[bodyStart:lineEnd], expandableClose); rel >= 0 {
		return bodyStart + rel, code, lineStart, true
	}
	for ls := nextLineStart(text, lineEnd); ls < len(text); {
		le := nextLineEnd(text, ls)
		if !code.take(text[ls:le]) {
			if rel := strings.Index(text[ls:le], expandableClose); rel >= 0 {
				return ls + rel, code, ls, true
			}
		}
		ls = nextLineStart(text, le)
	}
	return 0, code, 0, false
}

func formatExpandableBody(body string) string {
	body = strings.TrimPrefix(body, "\n")
	body = strings.TrimSuffix(body, "\n")
	return strings.ReplaceAll(body, "\n", "<br>")
}

func nextLineEnd(text string, pos int) int {
	if nl := strings.IndexByte(text[pos:], '\n'); nl >= 0 {
		return pos + nl
	}
	return len(text)
}

func nextLineStart(text string, lineEnd int) int {
	if lineEnd < len(text) && text[lineEnd] == '\n' {
		return lineEnd + 1
	}
	return lineEnd
}

// hardBreaks returns text, Markdown, with two spaces before each line break that ends a line of words outside a
// fenced code block and is followed by another line of words. Telegram's Markdown, compatible with GitHub Flavored
// Markdown, joins the lines of a paragraph by a space (a soft break); two spaces make the break a hard one, a line
// break, and at the end of any other block they are nothing.
func hardBreaks(text string) string {
	lines := strings.Split(text, "\n")
	var code fences
	for i, line := range lines[:len(lines)-1] {
		if !code.take(line) && strings.TrimSpace(line) != "" && strings.TrimSpace(lines[i+1]) != "" {
			lines[i] = line + "  "
		}
	}
	return strings.Join(lines, "\n")
}
