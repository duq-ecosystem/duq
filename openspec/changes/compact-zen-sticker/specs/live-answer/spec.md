## REMOVED Requirements

### Requirement: A compaction shows the compact Zen Duq custom emoji and live duck-humor thinking sections
**Reason**: Telegram strips custom emoji entities from bots without a Fragment username (falling back to the generic `🦆` emoji), and rotating prefixes with 64-rune titles caused jumping two-line wraps and mid-word cuts.
**Migration**: Covered by `A compaction shows the compact Zen Duq video sticker and steady single-line duck thinking`.

## ADDED Requirements

### Requirement: A compaction shows the compact Zen Duq video sticker and steady single-line duck thinking
While a turn compacts earlier history, the Telegram channel SHALL post the embedded `512×224` VP9-alpha Zen Duq `compaction.webm` via `sendSticker` once per compacting draft (reusing the returned `file_id` and deleting the message when compaction or the draft context ends) and stream deduplicated single-line `<tg-thinking>` drafts with a steady per-draft duck phrase and the latest completed heading trimmed on a word boundary (up to 30 runes).

#### Scenario: Owner sees the compact Zen Duq sticker and steady single-line duck caption during compaction
- **GIVEN** a running core whose context reaches the engine's request limit with the owner's next message
- **WHEN** the owner sends a message in Telegram and the turn compacts and answers
- **THEN** while compaction runs the chat shows Duq's own compact `512×224` animated Zen Cyber-Duck video sticker above a single-line shimmering `<tg-thinking>` caption whose duck phrase stays steady while completed headings update on whole-word boundaries without blinking, and once compaction ends the sticker is deleted and only the final answer remains

#### Scenario: Pipeline: A compacting turn streams summary progress and end-of-compaction transition
- **GIVEN** an agent on a channel with drafts whose context reaches the limit with the owner's next message
- **WHEN** the owner sends a message, the summarising call reports reasoning and then summary lines, and the answer call reports and returns the answer
- **THEN** every draft call of the turn carries the turn's draft identifier: first a compacting draft before the summarising call reports, then compacting drafts holding the summary text only (no internal reasoning and no answer text), then an empty non-compacting draft as soon as compaction ends, then the answer draft, and finally `Send`

#### Scenario: Pipeline: The compaction draft posts the compact Zen Duq video sticker and formats steady single-line duck headings
- **WHEN** a compacting draft starts empty, streams every prefix of a multi-section Markdown summary with parenthetical subtitles, long headings, and bullet lists, and transitions to a non-compacting draft or canceled context
- **THEN** the Telegram channel posts one silent `compaction.webm` `sendSticker` per compaction (reusing the cached `file_id` on subsequent compactions), deletes it when compaction or the draft context ends, ignores bullet lines and unchanged prefixes, keeps one steady duck phrase for the draft identifier, and trims completed headings cleanly on word boundaries inside `<tg-thinking>` with no `<b>`, `<i>`, or `<br>` tags
