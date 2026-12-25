# Tasks: compaction-zen-sticker

- [x] Embed `compaction.tgs` in `internal/channel/telegram`
- [x] Emit `endCompaction` and summary-only compaction progress in `internal/agent` by TDD
- [x] Show and delete the `.tgs` compaction sticker and render the deduplicated, strictly append-only Rich Markdown section caption in `internal/channel/telegram` by TDD
- [x] Run unit tests (`go test -short -race -count=1 ./...`), `golangci-lint`, `govulncheck`, `gitleaks`, and `openspec validate --all --strict`

## Production verification

- [ ] Trigger a real `context.compacted` turn on production and verify that the 60-FPS Zen Duq `.tgs` sticker and calm append-only section caption stream without flickering and vanish cleanly when the answer arrives, with zero `telegram draft not shown` errors
