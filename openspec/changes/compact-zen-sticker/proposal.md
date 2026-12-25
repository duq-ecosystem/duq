## Why

Telegram silently strips user-created `custom_emoji` entities from bots without a Fragment username (rendering the generic system `🦆` emoji instead of Duq's character), while changing the left duck quip on every section and keeping 64-rune subtitles wrapped the `<tg-thinking>` caption onto two lines and cut words mid-syllable.

## What Changes

- Replace `compaction.tgs` `custom_emoji` with `compaction.webm`, a `512×224` VP9+alpha animated sticker of Duq's Zen Cyber-Duck (`sendSticker` works on every bot without Fragment/Premium, renders compactly at `~87×87` px flush on the left without empty vertical padding, caches `file_id` after the first upload, and deletes via `deleteMessage` as soon as compaction or the draft context ends).
- Format `<tg-thinking>` as one neat single line: pick one steady duck-persona phrase per `draftID` (so the prefix never jumps mid-compaction) and append only completed top-level headings trimmed cleanly on whole-word boundaries (`<= 30` runes, subtitle tails stripped) with plain HTML escaping and zero nested tags.

## Capabilities

### Modified Capabilities
- `live-answer`: Update compaction draft behavior to use the compact `512×224` VP9-alpha Zen Duq `sendSticker` and steady single-line word-trimmed `<tg-thinking>` heading captions.

## Impact

- `internal/channel/telegram/compaction.webm`: Replaces `compaction.tgs` (`85 KB` `512×224` 30-FPS VP9+alpha).
- `internal/channel/telegram/draft.go`, `internal/channel/telegram/draft_test.go`: `sendSticker` with `file_id` caching, `deleteMessage` cleanup, steady per-`draftID` duck phrase, and word-boundary single-line heading extraction.
