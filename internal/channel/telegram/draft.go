package telegram

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Drafts = (*Channel)(nil)

// compactionSticker is the 512x512 60-FPS Lottie .tgs Zen Duq custom emoji shown at 96x96 while history compacts.
//
//go:embed compaction.tgs
var compactionSticker []byte

// Draft shows d in the private chat whose decimal identifier is address as the draft id: while d.Compacting is true,
// the compact 96x96 Zen Duq custom emoji above Telegram's thinking block with rotating duck-humor phrases and the
// latest completed summary section; otherwise one rich draft of the latest paragraph of the thinking in Telegram's
// thinking element, followed by the answer as far as it is written, or Telegram's "Thinking…" placeholder.
func (c *Channel) Draft(ctx context.Context, address string, id int64, d channel.Draft) {
	chatID, err := chat(address)
	if err == nil {
		if d.Compacting {
			c.showCompactionEmoji(ctx, chatID, id)
		} else {
			c.clearCompaction(ctx, chatID)
		}
	}
	text := richDraft(d)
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
	mu            sync.Mutex
	chats         map[int64]sentCompaction
	emojiID       string
	emojiDisabled bool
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

func (d *compactionDrafts) disableEmoji() {
	d.mu.Lock()
	d.emojiDisabled = true
	d.mu.Unlock()
}

func (c *Channel) showCompactionEmoji(ctx context.Context, chatID, draftID int64) {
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
	msgID := c.postCompactionEmoji(ctx, chatID)
	c.compacting.mu.Lock()
	var stop func() bool
	if msgID != 0 {
		cleanCtx := context.WithoutCancel(ctx)
		stop = context.AfterFunc(ctx, func() { c.clearCompaction(cleanCtx, chatID) })
	}
	c.compacting.chats[chatID] = sentCompaction{draftID: draftID, messageID: msgID, stop: stop}
	c.compacting.mu.Unlock()
}

func (c *Channel) postCompactionEmoji(ctx context.Context, chatID int64) int {
	emojiID := c.resolveCompactionEmoji(ctx, chatID)
	if emojiID == "" {
		return 0
	}
	sent, err := c.bot.SendMessage(ctx, &telego.SendMessageParams{
		ChatID:              telego.ChatID{ID: chatID},
		Text:                "🦆",
		Entities:            []telego.MessageEntity{{Type: telego.EntityTypeCustomEmoji, Offset: 0, Length: 2, CustomEmojiID: emojiID}},
		DisableNotification: true,
	})
	if err != nil {
		if isPermanent4xx(err) {
			c.compacting.disableEmoji()
		} else {
			c.noteDraftError(chatID, err)
		}
		return 0
	}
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

func (c *Channel) resolveCompactionEmoji(ctx context.Context, chatID int64) string {
	c.compacting.mu.Lock()
	id, disabled := c.compacting.emojiID, c.compacting.emojiDisabled
	c.compacting.mu.Unlock()
	if id != "" || disabled {
		return id
	}
	id, permanent := c.provisionCompactionEmoji(ctx, chatID)
	c.compacting.mu.Lock()
	if id != "" {
		c.compacting.emojiID = id
	} else if permanent {
		c.compacting.emojiDisabled = true
	}
	c.compacting.mu.Unlock()
	return id
}

func (c *Channel) provisionCompactionEmoji(ctx context.Context, chatID int64) (string, bool) {
	me, err := c.bot.GetMe(ctx)
	if err != nil || me.Username == "" {
		return "", isPermanent4xx(err)
	}
	setName := "duq_zen_1_by_" + strings.ToLower(me.Username)
	if id := c.lookupCustomEmoji(ctx, setName); id != "" {
		return id, false
	}
	uploaded, err := c.bot.UploadStickerFile(ctx, &telego.UploadStickerFileParams{
		UserID:        chatID,
		Sticker:       telego.InputFile{File: voiceReader{Reader: bytes.NewReader(compactionSticker), name: "compaction.tgs"}},
		StickerFormat: telego.StickerFormatAnimated,
	})
	if err != nil {
		return "", isPermanent4xx(err)
	}
	err = c.bot.CreateNewStickerSet(ctx, &telego.CreateNewStickerSetParams{
		UserID:      chatID,
		Name:        setName,
		Title:       "Duq",
		StickerType: telego.StickerTypeCustomEmoji,
		Stickers: []telego.InputSticker{{
			Sticker:   telego.InputFile{FileID: uploaded.FileID},
			Format:    telego.StickerFormatAnimated,
			EmojiList: []string{"🦆"},
		}},
	})
	if err != nil && !badRequest(err, "occupied") {
		return "", isPermanent4xx(err)
	}
	id := c.lookupCustomEmoji(ctx, setName)
	return id, id == ""
}

func (c *Channel) lookupCustomEmoji(ctx context.Context, setName string) string {
	set, err := c.bot.GetStickerSet(ctx, &telego.GetStickerSetParams{Name: setName})
	if err != nil || len(set.Stickers) == 0 {
		return ""
	}
	return set.Stickers[0].CustomEmojiID
}

func isPermanent4xx(err error) bool {
	code := apiError(err).ErrorCode
	return code >= http.StatusBadRequest && code < http.StatusInternalServerError && code != http.StatusTooManyRequests
}

// The tags of Telegram's thinking element and the bounds of a compacting line.
const (
	thinkingOpen            = "<tg-thinking>"
	thinkingClose           = "</tg-thinking>"
	compactionSectionRunes  = 64
	compactionFlatStepLines = 10
)

// compactionPrefix matches the Markdown block markers at the start of a summary line.
var compactionPrefix = regexp.MustCompile(`^(?:#+\s*|>+\s*|[-*+]\s+|\d+[.)]\s+|\[[ xX]\]\s+)+`)

// richDraft returns the Markdown of the rich draft that shows d.
func richDraft(d channel.Draft) string {
	if d.Compacting {
		return compactionRichDraft(d.Thinking)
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

func compactionRichDraft(summary string) string {
	count, section := latestCompactionSection(summary)
	if count == 0 || section == "" {
		return thinkingOpen + "✦ Ухожу в утиный дзен — перебираю память по пёрышкам…" + thinkingClose
	}
	return thinkingOpen + "✦ " + compactionQuip(count-1) + " · " + section + thinkingClose
}

func compactionQuip(step int) string {
	quips := [...]string{
		"Чищу пёрышки памяти",
		"Сортирую хлебные крошки",
		"Ныряю на дно контекста",
		"Отряхиваю лишнюю воду с крыльев",
		"Укладываю главное в гнездо",
		"Приглаживаю хохолок под кепкой",
		"Прессую старые кряки в кристалл",
		"Расправляю крылья перед ответом",
	}
	return quips[step%len(quips)]
}

func latestCompactionSection(summary string) (int, string) {
	lines := strings.Split(summary, "\n")
	count := 0
	latest := ""
	afterBlank := true
	sinceLast := 0
	for _, raw := range lines[:len(lines)-1] {
		if strings.TrimSpace(raw) == "" {
			afterBlank = true
			continue
		}
		cleaned := cleanCompactionLine(raw)
		if cleaned == "" {
			continue
		}
		if shouldEmitMilestone(count == 0, raw, afterBlank, sinceLast) {
			count++
			latest = html.EscapeString(truncateRunes(cleaned, compactionSectionRunes))
			sinceLast = 0
		} else if isUnindented(raw) {
			sinceLast++
		}
		afterBlank = false
	}
	return count, latest
}

func isUnindented(raw string) bool {
	return raw != "" && raw[0] != ' ' && raw[0] != '\t'
}

func shouldEmitMilestone(first bool, raw string, afterBlank bool, sinceLast int) bool {
	if first {
		return true
	}
	return isUnindented(raw) && (afterBlank || isHeadingLine(raw) || sinceLast >= compactionFlatStepLines)
}

func isHeadingLine(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "#") {
		return true
	}
	s = strings.TrimRight(s, ":")
	return len(s) > 4 && strings.HasPrefix(s, "**") && strings.HasSuffix(s, "**") && !strings.Contains(s[2:len(s)-2], "**")
}

func cleanCompactionLine(line string) string {
	s := strings.TrimSpace(line)
	if fence, _ := fenceOf(s); fence != "" || isRule(s) {
		return ""
	}
	s = compactionPrefix.ReplaceAllString(s, "")
	s = strings.NewReplacer("*", "", "`", "", "__", "", "~~", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func isRule(s string) bool {
	return len(s) >= 3 && (strings.Trim(s, "- ") == "" || strings.Trim(s, "* ") == "" || strings.Trim(s, "_ ") == "")
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return strings.TrimRight(string(runes[:limit-1]), " ") + "…"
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
