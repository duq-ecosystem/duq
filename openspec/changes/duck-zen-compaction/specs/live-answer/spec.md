## REMOVED Requirements

### Requirement: A compaction is shown in Telegram's native thinking block
**Reason**: Replaced by Duq's own compact `96×96` animated Zen Cyber-Duck `custom_emoji` and rotating duck-humor `<tg-thinking>` section captions so compaction reflects Duq's visual identity and persona without full-screen regular stickers or blinking nested tags.
**Migration**: Covered by `A compaction shows the compact Zen Duq custom emoji and live duck-humor thinking sections`.

## ADDED Requirements

### Requirement: A compaction shows the compact Zen Duq custom emoji and live duck-humor thinking sections
While a turn compacts earlier history, the Telegram channel SHALL lazily provision or reuse the bot's `.tgs` `custom_emoji` set (`duq_zen_1_by_<bot>`), post one silent `🦆` `custom_emoji` message per compaction and delete it when compaction ends, and stream deduplicated `<tg-thinking>` drafts with plain HTML-escaped duck-humor phrases and the latest completed section (up to 64 runes).

#### Scenario: Owner sees the compact Zen Duq animation and duck-humor thinking shimmer during compaction
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while compaction runs the chat shows the compact `96×96` animated Zen Cyber-Duck custom emoji above a shimmering `<tg-thinking>` block with rotating duck-humor captions and the latest completed summary section without blinking, and once compaction ends the emoji message is deleted and only the final answer remains with no `telegram draft not shown` in the log

#### Scenario: Pipeline: Compacting turns stream summary progress and end compaction before answering
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the summarising call reports, then compacting drafts holding the summary text only (no internal reasoning and no answer text), then an empty non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send`

#### Scenario: Pipeline: The compaction draft shows the compact Zen Duq custom emoji and duck-humor thinking sections
- **WHEN** a compacting draft starts empty, provisions or reuses the bot's `custom_emoji` set, streams every prefix of a multi-section Markdown summary, and transitions to a non-compacting draft or canceled context (including graceful fallback when `custom_emoji` creation is refused)
- **THEN** the Telegram channel posts one silent `🦆` `custom_emoji` message per compaction when supported, deletes it cleanly when compaction ends or the draft context closes, skips unchanged compacting drafts without calling Telegram, and sends `<tg-thinking>` containing rotating duck-humor phrases and plain HTML-escaped section titles with no `<b>`, `<i>`, or `<br>` tags
