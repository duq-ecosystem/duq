## REMOVED Requirements

### Requirement: A compaction is shown in the turn's draft while it runs
**Reason**: Telegram Web collapses `<tg-thinking>`-only drafts into a textless shimmer icon that blinks on frequent updates; replaced by the embedded 60-FPS `.tgs` Zen Duq animated sticker paired with a visible, deduplicated, strictly append-only Rich Markdown section caption.
**Migration**: Covered by `A compaction shows the zen sticker and an append-only caption`.

## ADDED Requirements

### Requirement: A compaction shows the zen sticker and an append-only caption
While a turn compacts earlier history in a channel with drafts, the Telegram channel SHALL post the embedded 60-FPS
`.tgs` sticker silently once for that draft and delete it when compaction ends or before sending to the chat, and SHALL
stream `sendRichMessageDraft` with `**Сжимаю контекст…**` plus up to 6 completed section lines (`  \n· _…_`, `<= 72`
runes each, escaped with `channel.Plain`), skipping calls whose compacting draft text has not changed.

#### Scenario: Owner sees the zen sticker and calm append-only caption during compaction
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while the compaction runs the chat shows the animated Zen Duq `.tgs` sticker above a visible draft caption
  starting with `Сжимаю контекст…` that appends completed summary sections without erasing earlier text or flickering,
  and when compaction ends the sticker is deleted and only the final answer remains with no `telegram draft not shown`

#### Scenario: Pipeline: A compacting turn clears compaction as soon as the summarising call ends
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer
  call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the
  summarising call reports, then compacting drafts holding the summary text only (no internal reasoning and no answer
  text), then an empty non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send`

#### Scenario: Pipeline: The compaction draft shows the zen sticker and appends summary sections without rewriting
- **WHEN** a compacting draft starts empty, streams every prefix of a multi-section Markdown summary, and then
  transitions to a non-compacting draft or `Send`
- **THEN** the Telegram channel sends `sendSticker` (`compaction.tgs`, `disable_notification` true) once, skips
  unchanged compacting drafts without calling Telegram, makes each `sendRichMessageDraft` text a strict byte-for-byte
  prefix extension of the previous one (`**Сжимаю контекст…**` followed by `  \n· _…_` lines), and calls `deleteMessage`
