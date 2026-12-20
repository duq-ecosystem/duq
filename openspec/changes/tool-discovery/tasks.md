## 1. The discovery

- [ ] 1.1 `tools.Tool`: `Deferred` and `Group` (D-1)
- [ ] 1.2 `internal/discovery`: `List` (scenarios "The model is listed the tools of the core and the two tools of
      the discovery", "Without a deferred tool nothing is added")
- [ ] 1.3 `tools_search` (scenarios "A search returns the definitions of what matches", "A search returns no more
      than the limit", "A search that finds nothing and a pattern that is not one say so")
- [ ] 1.4 `tools_call` (scenarios "A call reaches the tool with its arguments", "A name that is not found calls
      nothing")

## 2. The connectors and the agent

- [ ] 2.1 `connectors.Provider.List`: the two marks on a server's tool (scenario "The list holds what is kept,
      without the tools that are off" of `external-connectors`)
- [ ] 2.2 The text of a connection (D-4; scenario "The text of a connection names the tools on one line")
- [ ] 2.3 `agent.Limits.ToolsSearch` and the wrapper around the gate's view (D-3; scenario "A call of a tool with
      consequences becomes its pending approval")
- [ ] 2.4 `cmd/duq`: `DUQ_TOOLS_SEARCH_LIMIT`; `deploy/.env.example`, `deploy/compose.yaml`; the variable in
      `test/integration` and `test/compose`

## 3. Documents

- [ ] 3.1 `docs/architecture.md`, `AGENTS.md` (the rows of `internal/tools`, `internal/discovery`,
      `internal/connectors`, `internal/agent`, `cmd/duq`), `README.md`

## 4. Checks

- [ ] 4.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [ ] 4.2 After the deployment: every scenario without `Pipeline:` in the real Telegram on `antigravity`, `claude`
      and `native`
