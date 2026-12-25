# Design: compaction-zen-sticker

## Application (`internal/agent`)

- `compactionDraftOf(m dialog.Message)` returns `channel.Draft{Compacting: true, Thinking: m.Text()}`, streaming only
  the summary text (which grows monotonically in the conversation's language) and ignoring internal `dialog.Reasoning`.
- `turns.ensureDraft(ctx, t, live, compacting)`:
  - When `*live != nil && compacting`: calls `(*live).beginCompaction()` (`channel.Draft{Compacting: true}`).
  - When `*live != nil && !compacting`: calls `(*live).endCompaction()` (`channel.Draft{}`), immediately signalling the
    channel that compaction has ended before `answer` waits on prefill or returns `NO_REPLY`.

## Telegram Adapter (`internal/channel/telegram`)

- `//go:embed compaction.tgs` embeds the 512×512 60-FPS gzipped Lottie `.tgs` asset (`"tgs": 1`, 180 frames, 6.2 KB).
- `compactionStickers` on `Channel` tracks `map[int64]activeSticker` (`draftID int64`, `messageID int`, `lastText string`)
  under a mutex:
  - `showCompactionSticker(ctx, chatID, draftID)` posts `compaction.tgs` once via `bot.SendSticker`
    (`DisableNotification: true`) and records `(draftID, sent.MessageID)`.
  - While `d.Compacting` is `true`, `Draft` checks `sameCompactionDraft(chatID, id, text)`: when `text` equals the last
    successfully sent compacting draft text for `(chatID, id)`, `Draft` returns without calling Telegram or consuming a
    `pace` slot; after a successful `SendRichMessageDraft`, `noteCompactionDraft(chatID, id, text)` records `text`.
  - `clearCompactionSticker(ctx, chatID)` deletes the sticker on `!d.Compacting` and at the start of `Channel.send` and
    `Channel.SendVoice`, restoring the record if `DeleteMessage` is cut short by `context.Canceled`.
- `compactionRichDraft(summary string)`:
  - Fixed Rich Markdown header `**Сжимаю контекст…**` (outside `<tg-thinking>`, so Telegram Web, Desktop, and Mobile all
    display the live caption text directly instead of collapsing `<tg-thinking>` into a textless shimmer icon).
  - `compactionMilestones(summary)` inspects only `\n`-terminated completed lines `lines[:len(lines)-1]`, so every
    emitted milestone is immutable forever: it emits up to `6` cleaned, `channel.Plain`-escaped lines (`<= 72` runes
    each), appended as `  \n· _<milestone>_`, taking the first non-empty line, any unindented line immediately after a
    blank line, any unindented `#` or standalone `**…**` heading line, or every 10th unindented line in flat lists.

## Size Budget

| Package | Working LOC budget | Test LOC budget |
|---|---|---|
| `internal/agent` | +15 | +20 |
| `internal/channel/telegram` | +145 | +85 |
