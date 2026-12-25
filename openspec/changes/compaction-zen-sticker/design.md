# Design: compaction-zen-sticker

## Application (`internal/agent`)

- `compactionDraftOf(m dialog.Message)` concatenates trimmed `dialog.Reasoning` parts and trimmed `m.Text()` separated
  by `"\n"` when both are non-empty, so `Thinking` grows monotonically across reasoning-to-summary transitions while
  its last line is always the latest summary text once summary tokens start.
- `turns.ensureDraft(ctx, t, live, compacting)`:
  - When `*live != nil && compacting`: calls `(*live).beginCompaction()` (`channel.Draft{Compacting: true}`).
  - When `*live != nil && !compacting`: calls `(*live).endCompaction()` (`channel.Draft{}`), immediately signalling the
    channel that compaction has ended before `answer` waits on prefill or returns `NO_REPLY`.

## Telegram Adapter (`internal/channel/telegram`)

- `//go:embed compaction.tgs` embeds the 512×512 60-FPS gzipped Lottie `.tgs` asset (`"tgs": 1`, 180 frames, 6.2 KB).
- `compactionStickers` on `Channel` tracks `map[int64]activeSticker` (`draftID int64`, `messageID int`) under a mutex:
  - `showCompactionSticker(ctx, chatID, draftID)`: when `d.Compacting` is `true` and no sticker is recorded for
    `(chatID, draftID)`, clears any prior sticker for `chatID` and calls `bot.SendSticker` (`DisableNotification: true`,
    `compaction.tgs`), recording `(draftID, sent.MessageID)`. Failures are handled like draft errors (`429` holds pace,
    other non-canceled errors log `telegram draft not shown`) without failing the turn.
  - `clearCompactionSticker(ctx, chatID)`: called when `Draft` receives `!d.Compacting` (before `pace.allow` so rate
    limits never skip sticker cleanup), and at the start of `Channel.send` and `Channel.SendVoice`. Calls
    `bot.DeleteMessage`; if cancelled mid-flight (`context.Canceled`), restores the record so `send` / `SendVoice`
    deletes it under the delivery context. `message to delete not found` is ignored.
- `compactionRichDraft(progress string)`:
  - Orbital pulse (`✦ · ·`, `· ✦ ·`, `· · ✦`) indexed by `(runes / 12) % 3`.
  - Rotating zen status phrase (`compactionStage(runes)`): `"Ухожу в утиный дзен…"` for `< 36` runes, then cycling
    every 36 runes through `"Перебираю карточки прошлых ходов…"`, `"Отсеиваю лишний шум из памяти…"`,
    `"Складываю важные факты по полочкам…"`, `"Прессую историю в кристалл контекста…"`, and
    `"Навожу порядок в чертогах разума…"`.
  - Line 2 (`compactionLine(progress)`): finds the latest non-empty cleaned line and applies `slidingWindow(cleaned, 96)`
    — whole line when `<= 96` runes, else `"…"` followed by the trailing `95` runes trimmed to the next word boundary
    when a space lies within the first 24 runes — HTML-escaped inside `<br><i>…</i>`.

## Size Budget

| Package | Working LOC budget | Test LOC budget |
|---|---|---|
| `internal/agent` | +20 | +20 |
| `internal/channel/telegram` | +120 | +70 |
