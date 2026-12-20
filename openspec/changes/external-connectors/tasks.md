# Tasks

Every task goes by the cycle of `AGENTS.md`: one scenario, one test seen to fail for the reason expected, then only the
code that makes it pass. One commit per task.

## 1. The store

- [x] 1.1 `internal/connectors`, `internal/connectors/connectorstest` (D-1): the types, `Store`, the contract suite
      and the store in memory. Verified by `go test -short -race -count=1 ./internal/connectors/...`
- [x] 1.2 `internal/migrations/0002_connectors.sql`, `internal/connectors/postgres`, `test/integration` (D-1),
      covering `Pipeline: The store of connectors keeps its contract on Postgres`. Verified by
      `go test -race -count=1 -p 1 ./test/integration/`

## 2. The outside

- [x] 2.1 `internal/connectors/mcp` (D-2): `Tools` and `Call`, tested against a server of the Go SDK joined in the
      test's process through the test's `http.RoundTripper`; the 401, the result's text. Verified by
      `go test -short -race -count=1 ./internal/connectors/mcp/`
- [x] 2.2 `internal/connectors/registry`, `internal/connectors/featured.json` (D-3): `Search`, `Get`, the kept
      entries, the connector's name, the form of the shipped list. Verified by
      `go test -short -race -count=1 ./internal/connectors/...`

## 3. The core

- [x] 3.1 `internal/connectors` (D-4): `Manager` — the search, the connection, `Key`, covering the `Pipeline:`
      scenarios of the first two requirements of the delta but those of the command `/key`
- [x] 3.2 `internal/connectors` (D-4): `Manager` — the states, the list, the refresh, the removal, covering the
      `Pipeline:` scenarios of `The owner tells Duq how each tool runs` and
      `Duq lists, refreshes and removes what is connected`
- [x] 3.3 `internal/connectors` (D-5): `Provider`, covering `Pipeline: The managing tools carry their marks`,
      `Pipeline: The list holds what is kept, without the tools that are off` and
      `Pipeline: A call goes to the server under the tool's own name`
- [x] 3.4 `internal/connectors`, `internal/agent/connect.go` (D-4a): `Manager.Command` and the three commands of the
      core, covering the `Pipeline:` scenarios of `The same actions are commands of the core for debugging` and the
      two of `/key`. Verified by `go test -short -race -count=1 ./internal/connectors/... ./internal/agent/`
- [x] 3.5 `cmd/duq`, `deploy/.env.example`, `deploy/compose.yaml`, `.golangci.yaml` (D-5): the three variables, the
      provider behind the gate, the commands bound to `Manager.Command`, the import rules of the new packages.
      Verified by `go test -short -race -count=1 ./cmd/duq/ ./deploy/`
- [x] 3.6 `AGENTS.md`: the rows of the new packages and of the changed ones

- [x] 3.7 `internal/connectors` (D-4): the check of a managing tool's arguments, covering
      `Pipeline: A call with wrong arguments does nothing and names them`

- [ ] 3.8 `internal/connectors` (D-4): a shipped server's address connects the shipped server, covering
      `Pipeline: A shipped server's address connects the shipped server`
- [ ] 3.9 `internal/engine/antigravity` (D-6): the `_meta` of `session/new` and `session/load`, and the runtime
      started again when the offered tools change, covering the two `Pipeline:` scenarios of the delta of
      `architecture`

## 4. Checks and production

- [ ] 4.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go test -short -race -count=1 ./...`, `go test -race -count=1 -p 1 ./test/integration/`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 4.2 Pull request, CI green, merged by rebase, deployed; every scenario of the delta without `Pipeline:` is
      verified on production in the real Telegram, on the engines `antigravity`, `claude` and `native`; every
      server of `featured.json` is connected once, and one that does not connect is removed from the file

## Workflow follow-up

- Archive with `openspec-archive-change`; `docs/capabilities.md` marks `external-connectors` done.
