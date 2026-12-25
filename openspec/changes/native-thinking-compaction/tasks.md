# Tasks: native-thinking-compaction

- [x] Remove `compaction.tgs` and `sendSticker` / `deleteMessage` compaction plumbing from `internal/channel/telegram`
- [x] Render deduplicated single-line `<tg-thinking>` with official `AIActions` `<tg-emoji>` and plain escaped section titles by TDD
- [x] Run unit tests (`go test -short -race -count=1 ./...`), `golangci-lint`, `gitleaks`, and `openspec validate --all --strict`

## Production verification

- [ ] Trigger a real `context.compacted` turn on production and verify in Telegram that the compact `<tg-thinking>` line with `AIActions` animated icon and shimmering plain text updates smoothly by section without blinking and leaves only the final answer, with zero `telegram draft not shown` errors
