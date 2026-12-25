## 1. Specification & Red Tests

- [x] 1.1 Validate `duck-zen-compaction` with `openspec validate duck-zen-compaction --strict`
- [x] 1.2 Update `internal/channel/telegram/draft_test.go` and `internal/agent/live_test.go` with failing tests for `custom_emoji` provisioning/reuse, `96×96` single-emoji `sendMessage`/`deleteMessage` lifecycle (including canceled draft context cleanup and custom-emoji fallback), and rotating duck-humor `<tg-thinking>` plain escaped section drafts

## 2. Implementation & Verification

- [x] 2.1 Implement `compaction.tgs` `custom_emoji` provisioning/caching, standalone custom-emoji lifecycle, and rotating duck-humor `<tg-thinking>` drafts in `internal/channel/telegram`
- [x] 2.2 Pass `golangci-lint`, unit tests with `-race`, `diff-cover` >= 85%, `test/specs`, and live production Telegram Bot API verification
