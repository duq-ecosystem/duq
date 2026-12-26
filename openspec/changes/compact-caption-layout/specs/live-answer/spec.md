## REMOVED Requirements

### Requirement: A compaction shows the compact Zen Duq video sticker and steady single-line duck thinking
**Reason**: Sending only `<tg-thinking>` without a following paragraph left an empty trailing line in Telegram Web, and feather/nest phrases were redundant beside the Zen Cyber-Duck sticker.
**Migration**: Covered by `A compaction shows the compact Zen Duq video sticker and a two-line compacting caption`.

## ADDED Requirements

### Requirement: A compaction shows the compact Zen Duq video sticker and a two-line compacting caption
While a turn compacts earlier history, the Telegram channel SHALL post `compaction.webm` via `sendSticker` once per compacting draft (reusing `file_id` and deleting it when compaction or the draft context ends) and stream deduplicated two-line rich drafts: `<tg-thinking>Compacting context</tg-thinking>` followed by a plain-text paragraph (`Читаю историю…` or the latest completed heading trimmed on a word boundary up to 36 runes).

#### Scenario: Owner sees the compact Zen Duq sticker and aligned two-line compacting caption
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while compaction runs the chat shows the compact `512×224` Zen Cyber-Duck sticker above a two-line bubble (`Compacting context` shimmering on line 1 and the current section heading on line 2 beside the timestamp, with no empty bottom line), and once compaction ends the sticker is deleted and only the final answer remains

#### Scenario: Pipeline: Compaction turns stream summary progress and transition cleanly to the answer
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the summarising call reports, then compacting drafts holding the summary text only (no internal reasoning and no answer text), then an empty non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send`

#### Scenario: Pipeline: The compaction draft posts the Zen Duq video sticker and aligns a two-line compacting caption
- **WHEN** a compacting draft starts empty, streams every prefix of a multi-section Markdown summary with parenthetical subtitles, long headings, and bullet lists, and transitions to a non-compacting draft or canceled context
- **THEN** the Telegram channel posts one silent `compaction.webm` `sendSticker` per compaction (reusing `file_id` on subsequent compactions), deletes it when compaction or the draft context ends, ignores bullet lines and unchanged prefixes, and sends `<tg-thinking>Compacting context</tg-thinking>\n\n<plain line>` with headings trimmed cleanly on word boundaries
