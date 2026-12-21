## 1. The catalogue

- [x] 1.1 `catalogue` with `shipped`, `search`, `resolve` (D-1), with the test of the scenario `A shipped server resolves without the registry`; `Manager.Search`, `connector` and `command.go` use it; the fields `registry` and `featured` leave `Manager`

## 2. The vault

- [ ] 2.1 `vault` with the moved methods, `setKeys` and `forget` (D-2), with the tests of the scenarios `A server is reached with its kept key` and `Forgetting a server removes its key and its grant`; `access.go` becomes `vault.go`; `Manager`, `provider.go` and `signin.go` use it; the fields `secrets`, `mu`, `renewals` leave `Manager`

## 3. The rules

- [ ] 3.1 The row of `internal/connectors` in `AGENTS.md`
- [ ] 3.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code is at most 40 lines above the count before

## 4. Production

- [ ] 4.1 Deploy and verify on the production installation the scenario `The owner uses and lists the connected servers as before`
