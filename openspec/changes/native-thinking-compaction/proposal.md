# Proposal: native-thinking-compaction

## Why

Posting a separate 512×512 `.tgs` sticker plus a multi-line Rich Markdown bullet dump looks oversized and cluttered in
chat, while wrapping text inside `<b>` or `<i>` inside `<tg-thinking>` makes the text transparent under Telegram Web's
`-webkit-background-clip: text` shimmer gradient. Telegram's official Bot API 10.2+ pattern for AI activity is a single
compact `<tg-thinking>` block with an inline animated icon from `https://t.me/addemoji/AIActions` (`<tg-emoji>`) and
plain escaped text updated only when the active section changes.

## What Changes

- Remove the embedded `compaction.tgs` sticker (`sendSticker` / `deleteMessage`) and multi-line Markdown list caption
  from `internal/channel/telegram`.
- Render compacting drafts using Telegram's native `<tg-thinking>` block with the official `AIActions` animated sparkle
  icon (`<tg-emoji emoji-id="5573333417954639880">✨</tg-emoji>`) and plain HTML-escaped text (no `<b>`, `<i>`, or `<br>`
  child elements, so every character renders visibly with Telegram's native sweeping shimmer gradient):
  - `<tg-thinking><tg-emoji emoji-id="5573333417954639880">✨</tg-emoji> Сжимаю контекст…</tg-thinking>` initially,
  - `<tg-thinking><tg-emoji emoji-id="5573333417954639880">✨</tg-emoji> Сжимаю контекст · <section></tg-thinking>` as
    each completed summary section title (`<= 64` runes) arrives.
- Deduplicate unchanged compacting draft frames per `(chatID, draftID)` before calling Telegram or spending a `pace`
  slot, so Telegram's shimmer animation runs smoothly for seconds at a time without blinking.

## What Is Stored

- Nothing in Postgres or the journal: only the last sent compacting draft string per chat in process memory while
  compaction runs.

## What Is Deliberately Absent

- No `sendSticker` / `deleteMessage` calls or embedded `.tgs` binary asset.
- No child HTML formatting tags (`<b>`, `<i>`, `<br>`) inside `<tg-thinking>`.
- No timers or polling loops (`A-18`).
