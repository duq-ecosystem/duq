## 1. The discovery

- [x] 1.1 `tools.Tool`: `Deferred` and `Group` (D-1)
- [x] 1.2 `internal/discovery`: `List` (scenarios "The model is listed the tools of the core and the three tools
      of the discovery", "Without a deferred tool nothing is added"); its import rule in `.golangci.yaml`
- [x] 1.3 The listing (scenarios "The description lists the servers with their tools", "A long list becomes the
      numbers of tools")
- [x] 1.4 `tool_search` (scenarios "A word in the name counts more than one in the description", "A word matches
      the name of an argument", "A search returns no more than the limit", "A search that finds nothing and a
      query without a word say so")
- [x] 1.5 `tool_describe` (scenario "A description is the kept definition")
- [x] 1.6 `tool_call` (scenarios "A call reaches the tool with its arguments", "Arguments that do not fit the
      schema call nothing", "A name that is not found calls nothing")

## 2. The connectors and the agent

- [x] 2.1 `connectors.Provider.List`: the two marks on a server's tool (scenario "The list holds what is kept,
      without the tools that are off" of `external-connectors`)
- [ ] 2.2 The text of a connection (D-4; scenario "The text of a connection names the tools on one line")
- [ ] 2.3 `agent.Limits.ToolsSearch`, `ToolsListing` and the wrapper around the gate's view (D-3; scenario "A call
      of a tool with consequences becomes its pending approval")
- [ ] 2.4 `cmd/duq`: the two variables; `deploy/.env.example`, `deploy/compose.yaml`; the variables in
      `test/integration` and `test/compose`

## 3. Documents

- [ ] 3.1 `docs/architecture.md`, `AGENTS.md` (the rows of `internal/tools`, `internal/discovery`,
      `internal/connectors`, `internal/agent`, `cmd/duq`), `README.md`

## 4. Checks

- [ ] 4.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`
- [ ] 4.2 After the deployment: every scenario without `Pipeline:` in the real Telegram on `antigravity`, `claude`
      and `native`
