## REMOVED Requirements

### Requirement: A compaction is shown in the turn's draft while it runs
**Reason**: Replaced by the embedded 60-FPS `.tgs` Zen Duq animated sticker paired with a live rotating status and sliding teleprompter caption.
**Migration**: Covered by `A compaction shows the zen sticker and a live caption`.

## ADDED Requirements

### Requirement: A compaction shows the zen sticker and a live caption
While a turn compacts earlier history in a channel with drafts, the Telegram channel SHALL post the embedded 60-FPS
`.tgs` sticker silently once for that draft and delete it when compaction ends or before sending to the chat, and SHALL
stream `sendRichMessageDraft` with one `<tg-thinking>` block: line 1 pulses `✦ · ·`/`· ✦ ·`/`· · ✦` (every 12 runes)
with rotating zen phrases (every 36 runes), and `<br><i>` slides the latest 96 runes of the latest cleaned line.

#### Scenario: Owner sees the zen sticker and live caption during compaction
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while the compaction runs the chat shows the animated Zen Duq `.tgs` sticker above a live `<tg-thinking>`
  caption whose status phrase rotates and whose second line slides forward as the summary streams, and when compaction
  ends the sticker is deleted and only the final answer remains in the chat with no `telegram draft not shown` in the log

#### Scenario: Pipeline: A compacting turn clears compaction as soon as the summarising call ends
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer
  call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the
  summarising call reports, then compacting drafts with monotonic progress and no answer text, then an empty
  non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send` delivers the answer alone

#### Scenario: Pipeline: The compaction draft shows the zen sticker, rotating status, and sliding line
- **WHEN** a compacting draft starts with empty `Thinking`, streams multiline Markdown `Thinking` including a single
  line longer than 96 runes, and then transitions to a non-compacting draft or `Send`
- **THEN** the Telegram channel sends `sendSticker` (`compaction.tgs`, `disable_notification` true) once, updates
  `sendRichMessageDraft` with pulsing `✦ · ·`/`· ✦ ·`/`· · ✦`, rotating bold zen headers every 36 runes, and `<br><i>`
  holding the sliding 96-rune tail of the latest cleaned line, and calls `deleteMessage` once when compaction ends
