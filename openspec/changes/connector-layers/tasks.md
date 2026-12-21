## 1. The move

- [x] 1.1 `internal/connectors/manager`: the application moved with its tests, no behaviour changed; `cmd/duq` (D-1)
- [x] 1.2 The import rules of `.golangci.yaml` for the two packages (D-1)

## 2. The ports

- [x] 2.1 The test of `Pipeline: The callback answers the browser as before` in `internal/api`; `Authorize`, `Refuse`; no HTTP in the sign-ins (D-2)
- [x] 2.2 `Store` and `ToolStore`; the `nolint` removed (D-3)
- [x] 2.3 The test of `Pipeline: Of two sessions only the first renews a token`, green or adapted from the present one; `Grants` (D-4)

## 3. Written once

- [x] 3.1 The transports, `named`, `asked` (D-5)
- [x] 3.2 The test of `Pipeline: A name that is no tool is an error result`; `Manager.Tools`, `Manager.Call`, the thin provider (D-6)
- [x] 3.3 The two names unexported (D-7)

## 4. The rules

- [x] 4.1 A-2 and A-3 of `docs/architecture.md` where they speak of the connectors, the discovery and the MCP SDK; the rows of `AGENTS.md`
- [x] 4.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code before and after

## 5. Production

- [ ] 5.1 Deploy and verify on the production installation the scenario `The owner manages and uses the connected servers as before`
