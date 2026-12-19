# Tasks

Every task goes by the cycle of `AGENTS.md`: one scenario, one test seen to fail for the reason expected, then only the
code that makes it pass.

## 1. The switch

- [x] 1.1 `internal/install/switch.go`, `internal/install/switch_test.go` (D-2, steps 1 to 5): `switched`, covering
      `Pipeline: A switch to an engine with a runtime writes its variables`,
      `Pipeline: A switch to an engine without a runtime writes its variables`,
      `Pipeline: A switch to the engine of the installation changes nothing`,
      `Pipeline: An unknown engine is refused with the names of the engines`,
      `Pipeline: A missing runtime is refused with the install command` and
      `Pipeline: A directory without an installation is refused`. Verified by
      `go test -short -race -count=1 ./internal/install/`
- [x] 1.2 `internal/install/switch.go` (D-2, steps 6 to 8): `SwitchOptions` and `Switch`, which writes `.env`, runs the
      commands of `starting` and prints `Engine: <name>`. It runs Docker Compose, so no unit test runs it; verified by
      `go build ./...` and by 2.2
- [x] 1.3 `cmd/duq/switch.go`, `cmd/duq/main.go`, `cmd/duq/main_test.go` (D-1): the command `switch`, covering
      `Pipeline: A switch without its one argument prints the usage`. Verified by
      `go test -short -race -count=1 ./cmd/duq/`
- [x] 1.4 `AGENTS.md`: the rows of `cmd/duq` and `internal/install` name `duq switch`

## 2. Checks and production

- [ ] 2.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go test -short -race -count=1 ./...`, `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 2.2 Pull request, CI green, merged by rebase, deployed; on production
      `A switch to another engine and back needs no sign-in` is verified against the real Telegram, and production
      stays on `antigravity`

## Workflow follow-up

- Archive with `openspec-archive-change`; `docs/capabilities.md` marks `engine-switch` done.
