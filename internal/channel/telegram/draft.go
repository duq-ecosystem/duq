package telegram

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Drafts = (*Channel)(nil)

// compactionSticker is the 512x224 30-FPS VP9-alpha Zen Duq video sticker shown while earlier history compacts.
//
//go:embed compaction.webm
var compactionSticker []byte

// Draft shows d in the private chat whose decimal identifier is address as the draft id: while d.Compacting is true,
// the compact Zen Duq video sticker above a single-line thinking block with a steady duck phrase and the latest
// completed summary heading; otherwise one rich draft of the latest paragraph of the thinking in Telegram's thinking
// element, followed by the answer as far as it is written, or Telegram's "Thinking…" placeholder.
func (c *Channel) Draft(ctx context.Context, address string, id int64, d channel.Draft) {
	chatID, err := chat(address)
	if err == nil {
		if d.Compacting {
			c.showCompactionSticker(ctx, chatID, id)
		} else {
			c.clearCompaction(ctx, chatID)
		}
	}
	text := richDraftFor(id, d)
	if err == nil && d.Compacting && c.compacting.same(chatID, id, text) {
		return
	}
	switch {
	case err != nil:
	case !c.pace.allow(chatID, time.Now()):
		return
	case text == "":
		err = c.bot.SendMessageDraft(ctx, &telego.SendMessageDraftParams{ChatID: chatID, DraftID: int(id)})
	default:
		err = c.bot.SendRichMessageDraft(ctx, &telego.SendRichMessageDraftParams{
			ChatID: chatID, DraftID: int(id), RichMessage: telego.InputRichMessage{Markdown: text},
		})
		if err == nil && d.Compacting {
			c.compacting.note(chatID, id, text)
		}
	}
	c.noteDraftError(chatID, err)
}

func (c *Channel) noteDraftError(chatID int64, err error) {
	if wait, ok := retryAfter(err); ok {
		c.pace.hold(chatID, time.Now().Add(wait))
		c.log.Warn("telegram draft held", "retry_after", wait)
	} else if err != nil && !errors.Is(err, context.Canceled) {
		c.log.Error("telegram draft not shown", "error", err)
	}
}

type sentCompaction struct {
	draftID   int64
	messageID int
	text      string
	stop      func() bool
}

type compactionDrafts struct {
	mu        sync.Mutex
	chats     map[int64]sentCompaction
	stickerID string
}

func newCompactionDrafts() *compactionDrafts {
	return &compactionDrafts{chats: map[int64]sentCompaction{}}
}

func (d *compactionDrafts) same(chatID, draftID int64, text string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	cur, ok := d.chats[chatID]
	return ok && cur.draftID == draftID && cur.text == text
}

func (d *compactionDrafts) note(chatID, draftID int64, text string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cur := d.chats[chatID]
	if cur.draftID != draftID {
		cur = sentCompaction{draftID: draftID}
	}
	cur.text = text
	d.chats[chatID] = cur
}

func (d *compactionDrafts) cachedSticker() telego.InputFile {
	d.mu.Lock()
	id := d.stickerID
	d.mu.Unlock()
	if id != "" {
		return telego.InputFile{FileID: id}
	}
	return telego.InputFile{File: voiceReader{Reader: bytes.NewReader(compactionSticker), name: "compaction.webm"}}
}

func (d *compactionDrafts) rememberSticker(msg *telego.Message) {
	if msg == nil || msg.Sticker == nil || msg.Sticker.FileID == "" {
		return
	}
	d.mu.Lock()
	d.stickerID = msg.Sticker.FileID
	d.mu.Unlock()
}

func (c *Channel) showCompactionSticker(ctx context.Context, chatID, draftID int64) {
	if ctx.Err() != nil {
		return
	}
	c.compacting.mu.Lock()
	prev, had := c.compacting.chats[chatID]
	if had && prev.draftID == draftID {
		c.compacting.mu.Unlock()
		return
	}
	delete(c.compacting.chats, chatID)
	c.compacting.mu.Unlock()
	if had {
		if prev.stop != nil {
			prev.stop()
		}
		if prev.messageID != 0 {
			c.deleteCompactionMessage(context.WithoutCancel(ctx), chatID, prev.messageID)
		}
	}
	msgID := c.postCompactionSticker(ctx, chatID)
	c.compacting.mu.Lock()
	var stop func() bool
	if msgID != 0 {
		cleanCtx := context.WithoutCancel(ctx)
		stop = context.AfterFunc(ctx, func() { c.clearCompaction(cleanCtx, chatID) })
	}
	c.compacting.chats[chatID] = sentCompaction{draftID: draftID, messageID: msgID, stop: stop}
	c.compacting.mu.Unlock()
}

func (c *Channel) postCompactionSticker(ctx context.Context, chatID int64) int {
	sent, err := c.bot.SendSticker(ctx, &telego.SendStickerParams{
		ChatID:              telego.ChatID{ID: chatID},
		Sticker:             c.compacting.cachedSticker(),
		DisableNotification: true,
	})
	if err != nil {
		c.noteDraftError(chatID, err)
		return 0
	}
	c.compacting.rememberSticker(sent)
	return sent.MessageID
}

func (c *Channel) clearCompaction(ctx context.Context, chatID int64) {
	c.compacting.mu.Lock()
	cur, ok := c.compacting.chats[chatID]
	if !ok {
		c.compacting.mu.Unlock()
		return
	}
	delete(c.compacting.chats, chatID)
	c.compacting.mu.Unlock()
	if cur.stop != nil {
		cur.stop()
	}
	if cur.messageID != 0 {
		c.deleteCompactionMessage(context.WithoutCancel(ctx), chatID, cur.messageID)
	}
}

func (c *Channel) deleteCompactionMessage(ctx context.Context, chatID int64, messageID int) {
	err := c.bot.DeleteMessage(ctx, &telego.DeleteMessageParams{
		ChatID:    telego.ChatID{ID: chatID},
		MessageID: messageID,
	})
	if err != nil && !badRequest(err, "message to delete not found") {
		c.noteDraftError(chatID, err)
	}
}

// The tags of Telegram's thinking element and the bound of a single-line compacting heading.
const (
	thinkingOpen           = "<tg-thinking>"
	thinkingClose          = "</tg-thinking>"
	compactionHeadingRunes = 30
)

func richDraftFor(draftID int64, d channel.Draft) string {
	if d.Compacting {
		return compactionRichDraft(draftID, d.Thinking)
	}
	answer := cutMarkdown(hardBreaks(asWritten(d.Text)))[0]
	room := richLimit - len(units(answer)) - len(thinkingOpen+thinkingClose+"\n\n")
	thinking := escapedWithin(thinkingParagraph(d.Thinking), room)
	if thinking == "" && strings.TrimSpace(answer) == "" {
		return ""
	}
	if thinking == "" {
		return answer
	}
	element := thinkingOpen + thinking + thinkingClose
	if answer == "" {
		return element
	}
	return element + "\n\n" + answer
}

func compactionRichDraft(draftID int64, summary string) string {
	quip := compactionQuip(draftID)
	heading := latestCompactionHeading(summary)
	if heading == "" {
		return thinkingOpen + quip + "…" + thinkingClose
	}
	return thinkingOpen + quip + " · " + heading + thinkingClose
}

func compactionQuip(draftID int64) string {
	quips := [...]string{
		"Перебираю пёрышки памяти",
		"Навожу порядок под кепкой",
		"Укладываю главное в гнездо",
		"Сортирую хлебные крошки",
	}
	idx := int(draftID % int64(len(quips)))
	if idx < 0 {
		idx += len(quips)
	}
	return quips[idx]
}

func latestCompactionHeading(summary string) string {
	lines := strings.Split(summary, "\n")
	latest := ""
	for _, raw := range lines[:len(lines)-1] {
		if !isHeadingLine(raw) {
			continue
		}
		if cleaned := cleanCompactionHeading(raw); cleaned != "" {
			latest = html.EscapeString(truncateWords(cleaned, compactionHeadingRunes))
		}
	}
	return latest
}

func isHeadingLine(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "#") {
		return true
	}
	s = strings.TrimRight(s, ":")
	return len(s) > 4 && strings.HasPrefix(s, "**") && strings.HasSuffix(s, "**") && !strings.Contains(s[2:len(s)-2], "**")
}

func cleanCompactionHeading(line string) string {
	s := strings.TrimSpace(line)
	s = strings.TrimLeft(s, "# \t")
	s = strings.NewReplacer("*", "", "`", "", "__", "", "~~", "").Replace(s)
	s = strings.TrimRight(strings.Join(strings.Fields(s), " "), ":")
	for _, sep := range []string{" (", " — ", " – ", ": "} {
		if idx := strings.Index(s, sep); idx > 0 && len([]rune(s[:idx])) >= 6 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	return s
}

func truncateWords(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	for i := limit; i > 0; i-- {
		if runes[i] == ' ' {
			return strings.TrimRight(string(runes[:i]), " ,;.-") + "…"
		}
	}
	return string(runes[:limit-1]) + "…"
}

// asWritten returns answer, the Markdown of an answer that is still written, as Telegram is certain to draw it: the
// blocks it has finished, those before the last empty line that is outside a fenced code block and has a line after
// it, as they are, and the block being written as its characters, every mark of it escaped and no line of it
// indented. Nothing unfinished reaches Telegram's parser, so no construct of Markdown has a rule of its own here.
func asWritten(answer string) string {
	lines := strings.Split(answer, "\n")
	var code fences
	finished := 0
	for i, line := range lines[:len(lines)-1] {
		if !code.take(line) && strings.TrimSpace(line) == "" {
			finished = i + 1
		}
	}
	for i, line := range lines[finished:] {
		lines[finished+i] = channel.Plain(strings.TrimLeft(line, " \t"))
	}
	return strings.Join(lines, "\n")
}

// thinkingParagraph returns the latest paragraph of the reasoning that has words, paragraphs being separated by an
// empty line, without the white space around it.
func thinkingParagraph(reasoning string) string {
	paragraphs := strings.Split(reasoning, "\n\n")
	for i := len(paragraphs) - 1; i >= 0; i-- {
		if paragraph := strings.TrimSpace(paragraphs[i]); paragraph != "" {
			return paragraph
		}
	}
	return ""
}

// escapedWithin returns text with its &, <, >, ' and " written as entities when that fits in room UTF-16 code units;
// else its first whole characters, each written as it is in that form, as many as fit beside a closing '…', and the
// '…'; nothing when not even the '…' fits.
func escapedWithin(text string, room int) string {
	if escaped := html.EscapeString(text); len(units(escaped)) <= room {
		return escaped
	}
	if room < 1 {
		return ""
	}
	var b strings.Builder
	used := len(units("…"))
	for _, r := range text {
		e := html.EscapeString(string(r))
		if used += len(units(e)); used > room {
			break
		}
		b.WriteString(e)
	}
	return b.String() + "…"
}

// retryAfter returns the wait a 429 of Telegram names.
func retryAfter(err error) (time.Duration, bool) {
	apiErr := apiError(err)
	if apiErr.ErrorCode != http.StatusTooManyRequests || apiErr.Parameters == nil {
		return 0, false
	}
	return time.Duration(apiErr.Parameters.RetryAfter) * time.Second, true
}

// pace keeps, per chat and while the core runs, the times of the latest draft calls and the time before which a 429
// forbade calls. It counts the calls of each window exactly: a token bucket would allow a burst above Telegram's limit.
type pace struct {
	limits []limit
	// longest is the longest window of the limits: an older call counts for none.
	longest time.Duration
	mu      sync.Mutex
	chats   map[int64]*chatPace
}

type chatPace struct {
	calls []time.Time
	until time.Time
}

// limit is at most calls draft calls to one chat within any within.
type limit struct {
	calls  int
	within time.Duration
}

func newPace(limits []limit) *pace {
	p := &pace{limits: limits, chats: map[int64]*chatPace{}}
	for _, l := range limits {
		p.longest = max(p.longest, l.within)
	}
	return p
}

// allow reports whether a draft call to the chat may be made at now, and records it when it may: not before a 429's
// wait has passed, and not when any limit already has its calls within its window before now.
func (p *pace) allow(chatID int64, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.chat(chatID)
	if now.Before(c.until) {
		return false
	}
	recent := c.calls[:0]
	for _, at := range c.calls {
		if now.Sub(at) < p.longest {
			recent = append(recent, at)
		}
	}
	c.calls = recent
	for _, l := range p.limits {
		within := 0
		for _, at := range c.calls {
			if now.Sub(at) < l.within {
				within++
			}
		}
		if within >= l.calls {
			return false
		}
	}
	c.calls = append(c.calls, now)
	return true
}

// hold makes no draft call to the chat allowed before until.
func (p *pace) hold(chatID int64, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chat(chatID).until = until
}

// chat returns the record of the chat, a new one for a chat without one; p.mu is held.
func (p *pace) chat(chatID int64) *chatPace {
	c := p.chats[chatID]
	if c == nil {
		c = &chatPace{}
		p.chats[chatID] = c
	}
	return c
}
