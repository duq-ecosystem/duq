## REMOVED Requirements

### Requirement: A compaction shows the zen sticker and an append-only caption
**Reason**: Replaced by Telegram's official Bot API 10.2+ compact `<tg-thinking>` indicator with an inline `AIActions` `<tg-emoji>` animated icon and plain direct text (avoiding giant 512×512 stickers, multi-line Markdown dumps, and `<b>`/`<i>` transparency inside `-webkit-background-clip: text`).
**Migration**: Covered by `A compaction is shown in Telegram's native thinking block`.

## ADDED Requirements

### Requirement: A compaction is shown in Telegram's native thinking block
While a turn compacts earlier history in a channel with drafts, the Telegram channel SHALL stream `sendRichMessageDraft`
with one `<tg-thinking>` block holding `<tg-emoji emoji-id="5573333417954639880">✨</tg-emoji> ` and plain HTML-escaped
text (`Сжимаю контекст…`, or `Сжимаю контекст · <section>` up to 64 runes for the latest completed section), with no
other HTML tags and skipping unchanged compacting drafts.

#### Scenario: Owner sees the native thinking shimmer and inline animated icon during compaction
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while the compaction runs the chat shows one compact `<tg-thinking>` block with the animated `AIActions`
  icon and shimmering `Сжимаю контекст…` / `Сжимаю контекст · <section>` text without blinking or posting separate
  stickers, and after the turn ends only the final answer remains with no `telegram draft not shown` in the log

#### Scenario: Pipeline: A compacting turn streams summary progress and clears compaction when summarising ends
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer
  call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the
  summarising call reports, then compacting drafts holding the summary text only (no internal reasoning and no answer
  text), then an empty non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send`

#### Scenario: Pipeline: The compaction draft uses native tg-thinking with AIActions emoji and plain escaped section text
- **WHEN** a compacting draft starts empty, streams every prefix of a multi-section Markdown summary, and then
  transitions to a non-compacting draft and `Send`
- **THEN** the Telegram channel makes no `sendSticker` or `deleteMessage` calls, skips unchanged compacting drafts
  without calling Telegram, and sends `<tg-thinking><tg-emoji emoji-id="5573333417954639880">✨</tg-emoji> …</tg-thinking>`
  containing plain escaped direct text with no `<b>`, `<i>`, or `<br>` tags
