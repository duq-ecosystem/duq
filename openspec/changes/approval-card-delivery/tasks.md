# Tasks

Every task goes by the cycle of `AGENTS.md`: one scenario, one test seen to fail for the reason expected, then only the
code that makes it pass.

## 1. Telegram adapter

- [ ] 1.1 `internal/channel/telegram/approval.go` (D-1): `tooOld` and its use in `takeCallback`, covering
      `Pipeline: A press acknowledged too late is still taken` and
      `Pipeline: Another failure of the acknowledgement leaves the update unconfirmed`. Verified by
      `go test -short -race -count=1 ./internal/channel/telegram/`
- [ ] 1.2 `internal/channel/telegram/approval.go` (D-2): `messageLimit` and the sending of a card in the parts of
      `split`, covering `Pipeline: A card longer than one message is sent in parts with the buttons under the last`.
      Verified by `go test -short -race -count=1 ./internal/channel/telegram/`

## 2. Checks and production

- [ ] 2.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go test -short -race -count=1 ./...`, `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 2.2 Pull request, CI green, merged by rebase, deployed; on production the core is healthy and an owner's message
      gets its answer

## Workflow follow-up

- Archive with `openspec-archive-change`. A press and a long card in the real Telegram are seen with the first
  connected tool of `35 external-connectors`: production offers no tool before it.
