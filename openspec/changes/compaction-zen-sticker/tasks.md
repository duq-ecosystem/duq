# Tasks: compaction-zen-sticker

- [x] Embed `compaction.tgs` in `internal/channel/telegram`
- [x] Emit `endCompaction` and monotonic compaction progress in `internal/agent` by TDD
- [x] Show and delete the `.tgs` compaction sticker and render the live rotating/sliding `<tg-thinking>` caption in `internal/channel/telegram` by TDD
- [x] Run unit tests (`go test -short -race -count=1 ./...`), `golangci-lint`, `govulncheck`, `gitleaks`, and `openspec validate --all --strict`

## Production verification

- [ ] Trigger a real `context.compacted` turn on production and verify with the owner in Telegram that the 60-FPS Zen Duq `.tgs` sticker and live rotating/sliding caption appear during compaction and vanish cleanly when the answer arrives, with zero `telegram draft not shown` errors
