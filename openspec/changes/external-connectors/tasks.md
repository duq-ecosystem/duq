# Tasks

Every task goes by the cycle of `AGENTS.md`: one scenario, one test seen to fail for the reason expected, then only the
code that makes it pass. One commit per task.

## 1. The store

- [ ] 1.1 `internal/connectors`, `internal/connectors/connectorstest` (D-1): the types, `Store`, the contract suite
      and the store in memory. Verified by `go test -short -race -count=1 ./internal/connectors/...`
- [ ] 1.2 `internal/migrations/0002_connectors.sql`, `internal/connectors/postgres`, `test/integration` (D-1),
      covering `Pipeline: The store of connectors keeps its contract on Postgres`. Verified by
      `go test -race -count=1 -p 1 ./test/integration/`

## 2. The outside

- [ ] 2.1 `internal/connectors/mcp` (D-2): `Tools` and `Call`, tested against a server of the Go SDK joined in the
      test's process through the test's `http.RoundTripper`; the 401, the result's text. Verified by
      `go test -short -race -count=1 ./internal/connectors/mcp/`
- [ ] 2.2 `internal/connectors/registry`, `internal/connectors/featured.json` (D-3): `Search`, `Get`, the kept
      entries, the connector's name, the form of the shipped list. Verified by
      `go test -short -race -count=1 ./internal/connectors/...`

## 3. The channel

- [ ] 3.1 `internal/channel`, `internal/channel/telegram`, `internal/agent/engine.go` (D-6), covering the four
      scenarios of `A channel sends messages with choices`. Verified by
      `go test -short -race -count=1 ./internal/channel/... ./internal/agent/`

## 4. The core

- [ ] 4.1 `internal/connectors` (D-5): `Provider`, covering
      `Pipeline: The list holds what is kept, without the tools that are off` and
      `Pipeline: A call goes to the server under the tool's own name`
- [ ] 4.2 `internal/agent/connect.go` (D-4): `/connect`, the connection and `/key`, covering every `Pipeline:`
      scenario of the first three requirements of the delta
- [ ] 4.3 `internal/agent/connect.go` (D-4): the tools' message and its presses, `/connectors`, refresh, removal,
      the commands without buttons, covering the remaining `Pipeline:` scenarios of the delta but the Postgres one
- [ ] 4.4 `cmd/duq`, `deploy/.env.example`, `deploy/compose.yaml`, `.golangci.yaml` (D-5): the three variables, the
      provider behind the gate, the import rules of the new packages. Verified by
      `go test -short -race -count=1 ./cmd/duq/ ./deploy/`
- [ ] 4.5 `AGENTS.md`: the rows of the new packages and of the changed ones

## 5. Checks and production

- [ ] 5.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go test -short -race -count=1 ./...`, `go test -race -count=1 -p 1 ./test/integration/`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 5.2 Pull request, CI green, merged by rebase, deployed; every scenario of the delta without `Pipeline:` is
      verified on production in the real Telegram, on the engines `antigravity`, `claude` and `native`; every
      server of `featured.json` is connected once, and one that does not connect is removed from the file

## Workflow follow-up

- Archive with `openspec-archive-change`; `docs/capabilities.md` marks `external-connectors` done.
