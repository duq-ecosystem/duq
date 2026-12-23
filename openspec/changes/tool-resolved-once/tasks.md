A refactoring: the tests that hold the behaviour stay green through it, and the cases the port gains are written
first.

## 1. A tool carries its call

- [x] 1.1 `Pipeline: Every listed tool carries its call`: the case of the contract of `toolstest`; `Tool.Call`,
  `tools.ProviderFunc`, `Memory`
- [x] 1.2 The gate, the discovery, the connectors' manager and the tools of a served request are each a
  `ProviderFunc` (D-2, D-3); the lookups by name of each are deleted
- [x] 1.3 `Pipeline: A tool found once is called without being found again`: one list of the provider under the
  discovery and the gate, one read of the connectors by the manager's provider
- [x] 1.4 `Pipeline: A deferred tool called by its own name is not offered` replaces the two tests of the removed
  requirement

## 2. A failure is refused or not

- [x] 2.1 `connectors.Failure` holds `Refused` and its cause; `Kind`, `Answered`, `Unreachable` are deleted; the
  contract of `Servers`, the servers in memory, the client of `internal/connectors/mcp` and the manager follow

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. The archive

- [ ] 4.1 Archive the change after `outside-bound-one-rule` and `connector-error-kinds`: `openspec-archive-change`
