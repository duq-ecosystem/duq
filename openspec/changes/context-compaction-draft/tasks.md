# Tasks: context-compaction-draft

- [x] Add `Compacting bool` to `channel.Draft` and record compacting drafts in `channeltest.Channel.Draft`
- [x] Stream compaction progress through `drafter` in `internal/agent` (`live.go`, `turns.go`) by TDD
- [x] Render the animated two-line `<tg-thinking>` compaction block in `internal/channel/telegram/draft.go` by TDD
- [x] Run unit tests (`go test -short -race -count=1 ./...`), `golangci-lint`, `govulncheck`, `gitleaks`, and `openspec validate --all --strict`

## Production verification

- [ ] Trigger a real `context.compacted` turn on production and verify the live compaction draft in Telegram (`Перебираю пёрышки памяти…` + rolling line, replaced cleanly by the final answer with zero `telegram draft not shown` errors)
