# Design: native-thinking-compaction

## Telegram Adapter (`internal/channel/telegram`)

- `compactionDrafts` tracks `map[int64]sentCompaction` (`draftID int64`, `text string`) under a `sync.Mutex`:
  - `same(chatID, draftID, text)` returns `true` when `d.Compacting` renders the exact same string already delivered
    for `(chatID, draftID)`, skipping both `pace.allow` and `SendRichMessageDraft`.
  - `note(chatID, draftID, text)` records `text` once `SendRichMessageDraft` succeeds.
  - `clear(chatID)` forgets the chat's entry whenever `!d.Compacting`, `Channel.send`, or `Channel.SendVoice` runs.
- `compactionRichDraft(summary string)`:
  - Prefix inside `<tg-thinking>…</tg-thinking>`:
    `<tg-emoji emoji-id="5573333417954639880">✨</tg-emoji> ` (official `https://t.me/addemoji/AIActions` animated
    sparkles with `✨` Unicode fallback).
  - Text node: `"Сжимаю контекст…"` when `latestCompactionSection(summary)` is empty, else
    `"Сжимаю контекст · " + section` (`html.EscapeString(truncateRunes(cleaned, 64))`), with zero `<b>`, `<i>`, or `<br>`
    elements so Chromium's `-webkit-background-clip: text` shimmer gradient renders every character visibly.
  - `latestCompactionSection(summary)` inspects `\n`-terminated completed lines `lines[:len(lines)-1]` and updates the
    current section on the first non-empty cleaned line, any unindented line after a blank line, any unindented `#` or
    standalone `**…**` heading line, or every 10th unindented line in flat lists.

## Size Budget

| Package | Working LOC budget | Test LOC budget |
|---|---|---|
| `internal/channel/telegram` | -40 (net reduction) | +10 |
