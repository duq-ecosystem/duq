## Why

In Telegram Web, sending only a `<tg-thinking>` block with no paragraph below it renders an empty-looking trailing line (`..`) above the timestamp, and keeping the status label and section heading on one line prevented the heading from breaking cleanly onto its own line; meanwhile, playful feather/nest phrases were unnecessary once the compact Zen Cyber-Duck sticker already conveys Duq's character.

## What Changes

- Replace the per-draft feather/nest phrases in `internal/channel/telegram/draft.go` with a clean two-line rich draft layout: `<tg-thinking>Compacting context</tg-thinking>` on the top line followed by a plain-text paragraph on the second line (`Читаю историю…` initially, then the latest completed heading trimmed on a whole-word boundary up to 36 runes).
- Keep the compact `512×224` VP9-alpha `compaction.webm` Zen Cyber-Duck video sticker lifecycle unchanged.

## Capabilities

### Modified Capabilities
- `live-answer`: Update the compaction draft caption format to a clean two-line `<tg-thinking>Compacting context</tg-thinking>\n\n<status>` layout without an empty bottom row.

## Impact

- `internal/channel/telegram/draft.go`, `internal/channel/telegram/draft_test.go`: Simplified `compactionRichDraft` and updated unit tests.
