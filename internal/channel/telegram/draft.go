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
	"unicode/utf8"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Drafts = (*Channel)(nil)

// compactionSticker is the 512x512 60-FPS Lottie .tgs sticker shown while a turn compacts earlier conversation history.
//
//go:embed compaction.tgs
var compactionSticker []byte

// Draft shows d in the private chat whose decimal identifier is address as the draft id: while d.Compacting is true,
// the animated Zen Duq .tgs sticker above a live rotating/sliding thinking caption; otherwise one rich draft of the
// latest paragraph of the thinking in Telegram's thinking element, followed by the answer as far as it is written, or
// Telegram's "Thinking…" placeholder while there is nothing to show.
func (c *Channel) Draft(ctx context.Context, address string, id int64, d channel.Draft) {
	chatID, err := chat(address)
	if err == nil {
		if d.Compacting {
			c.showCompactionSticker(ctx, chatID, id)
		} else {
			c.clearCompactionSticker(ctx, chatID)
		}
	}
	switch text := richDraft(d); {
	case err != nil:
	case !c.pace.allow(chatID, time.Now()):
		return
	case text == "":
		err = c.bot.SendMessageDraft(ctx, &telego.SendMessageDraftParams{ChatID: chatID, DraftID: int(id)})
	default:
		err = c.bot.SendRichMessageDraft(ctx, &telego.SendRichMessageDraftParams{
			ChatID: chatID, DraftID: int(id), RichMessage: telego.InputRichMessage{Markdown: text},
		})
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

type activeSticker struct {
	draftID   int64
	messageID int
}

type compactionStickers struct {
	mu    sync.Mutex
	chats map[int64]activeSticker
}

func newCompactionStickers() *compactionStickers {
	return &compactionStickers{chats: map[int64]activeSticker{}}
}

func (c *Channel) showCompactionSticker(ctx context.Context, chatID, draftID int64) {
	if ctx.Err() != nil {
		return
	}
	c.stickers.mu.Lock()
	prev, had := c.stickers.chats[chatID]
	if had && prev.draftID == draftID {
		c.stickers.mu.Unlock()
		return
	}
	delete(c.stickers.chats, chatID)
	c.stickers.mu.Unlock()
	if had {
		c.deleteSticker(ctx, chatID, prev.messageID)
	}
	sent, err := c.bot.SendSticker(ctx, &telego.SendStickerParams{
		ChatID:              telego.ChatID{ID: chatID},
		Sticker:             telego.InputFile{File: voiceReader{Reader: bytes.NewReader(compactionSticker), name: "compaction.tgs"}},
		DisableNotification: true,
	})
	if err != nil {
		c.noteDraftError(chatID, err)
		return
	}
	c.stickers.mu.Lock()
	c.stickers.chats[chatID] = activeSticker{draftID: draftID, messageID: sent.MessageID}
	c.stickers.mu.Unlock()
}

func (c *Channel) clearCompactionSticker(ctx context.Context, chatID int64) {
	if ctx.Err() != nil {
		return
	}
	c.stickers.mu.Lock()
	cur, ok := c.stickers.chats[chatID]
	if !ok {
		c.stickers.mu.Unlock()
		return
	}
	delete(c.stickers.chats, chatID)
	c.stickers.mu.Unlock()
	if !c.deleteSticker(ctx, chatID, cur.messageID) {
		c.stickers.mu.Lock()
		if _, exists := c.stickers.chats[chatID]; !exists {
			c.stickers.chats[chatID] = cur
		}
		c.stickers.mu.Unlock()
	}
}

func (c *Channel) deleteSticker(ctx context.Context, chatID int64, messageID int) bool {
	err := c.bot.DeleteMessage(ctx, &telego.DeleteMessageParams{
		ChatID:    telego.ChatID{ID: chatID},
		MessageID: messageID,
	})
	if errors.Is(err, context.Canceled) {
		return false
	}
	if err != nil && !badRequest(err, "message to delete not found") {
		c.noteDraftError(chatID, err)
	}
	return true
}

// The tags of Telegram's thinking element and the pacing of a compacting caption.
const (
	thinkingOpen          = "<tg-thinking>"
	thinkingClose         = "</tg-thinking>"
	compactionPulseRunes  = 12
	compactionStageRunes  = 36
	compactionWindowRunes = 96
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

func compactionRichDraft(progress string) string {
	runes := utf8.RuneCountInString(progress)
	pulses := [...]string{"✦ · ·", "· ✦ ·", "· · ✦"}
	pulse := pulses[(runes/compactionPulseRunes)%len(pulses)]
	header := pulse + " <b>" + compactionStage(runes) + "</b>"
	line := compactionLine(progress)
	if line == "" {
		return thinkingOpen + header + thinkingClose
	}
	return thinkingOpen + header + "<br><i>" + line + "</i>" + thinkingClose
}

func compactionStage(runes int) string {
	if runes < compactionStageRunes {
		return "Ухожу в утиный дзен…"
	}
	stages := [...]string{
		"Перебираю карточки прошлых ходов…",
		"Отсеиваю лишний шум из памяти…",
		"Складываю важные факты по полочкам…",
		"Прессую историю в кристалл контекста…",
		"Навожу порядок в чертогах разума…",
	}
	return stages[((runes-compactionStageRunes)/compactionStageRunes)%len(stages)]
}

func compactionLine(progress string) string {
	lines := strings.Split(progress, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if cleaned := cleanCompactionLine(lines[i]); cleaned != "" {
			return html.EscapeString(slidingWindow(cleaned, compactionWindowRunes))
		}
	}
	return ""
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

func slidingWindow(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	tail := string(runes[len(runes)-(limit-1):])
	if sp := strings.IndexByte(tail, ' '); sp > 0 && sp < 24 {
		tail = strings.TrimLeft(tail[sp+1:], " ")
	}
	return "…" + tail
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
