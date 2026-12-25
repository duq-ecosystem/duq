## Why

Replacing Duq's custom animated `.tgs` cyber-duck and duck-themed humor with a generic white `AIActions` star and a static `"Сжимаю контекст"` prefix stripped away Duq's character and ignored the original design goal: keeping Duq's own meditating cyber-duck animation (smaller than a full-screen `512×512` regular sticker) paired with live, non-blinking duck-humor captions as each summary section completes.

Telegram's Bot API and client renderer (`StickerTypeCustomEmoji` + single-emoji `SendMessage`) render a single standalone animated `.tgs` custom emoji without a bubble background at `96×96` px (`emoji-big` `just-media`, ~3× smaller in dimension and ~7× smaller in area than a regular `256×256` sticker), while `<tg-thinking>` renders plain escaped direct text in Telegram's smooth 2-second purple shimmer wave without blinking when deduplicated by completed summary section.

## What Changes

- Re-embed Variant 1 `internal/channel/telegram/compaction.tgs` (60-FPS Lottie `.tgs` Zen Cyber-Duck levitating in golden aura rings with orbiting memory cards) and lazily provision/reuse the bot's deterministic `custom_emoji` sticker set (`duq_zen_1_by_<bot_username>`) via `getMe`, `getStickerSet`, `uploadStickerFile`, and `createNewStickerSet` (`sticker_type: "custom_emoji"`), falling back gracefully to text-only `<tg-thinking>` if custom emojis are unsupported.
- At the start of a compacting turn, post one silent standalone custom-emoji message (`"🦆"` with `custom_emoji` entity, rendered by Telegram at `96×96` px without a bubble) above the live draft, and delete it via `deleteMessage` (`context.WithoutCancel`) as soon as compaction transitions to the answer phase, `Send`/`SendVoice` runs, or the draft context ends.
- Stream deduplicated `<tg-thinking>` rich drafts below the compact cyber-duck using rotating duck-humor phrases (`Ухожу в утиный дзен — перебираю память по пёрышкам…`, then `Чищу пёрышки памяти · <раздел>`, `Сортирую хлебные крошки · <раздел>`, `Ныряю на дно контекста · <раздел>`, etc.) as plain HTML-escaped direct text with no nested `<b>`/`<i>`/`<br>` tags so Telegram's `-webkit-background-clip: text` purple shimmer stays visible and never blinks.

## Capabilities

### Modified Capabilities
- `live-answer`: Replace the generic `AIActions` `"Сжимаю контекст"` compaction draft requirement with the compact `96×96` Zen Duq `custom_emoji` animation and rotating duck-humor `<tg-thinking>` section captions.

## Impact

- `internal/channel/telegram/compaction.tgs`: Re-added (`6.2 KB` 60-FPS Lottie `.tgs`).
- `internal/channel/telegram/draft.go`, `internal/channel/telegram/send.go`, `internal/channel/telegram/draft_test.go`, `internal/agent/live_test.go`: Custom emoji set provisioning/caching, single-emoji `96×96` lifecycle cleanup, rotating duck-humor `<tg-thinking>` section drafts, and 100% unit test coverage.
