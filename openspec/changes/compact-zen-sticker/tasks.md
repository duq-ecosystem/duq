## 1. Specification & Red Tests

- [x] 1.1 Validate `compact-zen-sticker` with `openspec validate compact-zen-sticker --strict`
- [x] 1.2 Update `internal/channel/telegram/draft_test.go` with failing tests for `compaction.webm` `sendSticker` (`file_id` reuse + `deleteMessage` cleanup) and steady single-line word-trimmed `<tg-thinking>` duck captions

## 2. Implementation & Verification

- [x] 2.1 Implement `compaction.webm` `sendSticker` lifecycle and steady single-line `<tg-thinking>` heading captions in `internal/channel/telegram/draft.go`
- [x] 2.2 Pass `golangci-lint`, `-race` unit tests, `test/specs`, CI/CD (<2m), and direct Bot API live check on prod with zero LLM calls
