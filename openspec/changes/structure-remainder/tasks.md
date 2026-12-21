## 1. The name of a node

- [x] 1.1 `nodes.ValidName` with the test of the `Pipeline:` scenario; the four packages call it and lose their compiled copies

## 2. The tests

- [x] 2.1 The tests of the secrets and of `internal/credentials/store` name no adapter (D-2)
- [x] 2.2 The tests of `cmd/duq` take the channel's name from the registry (D-2)

## 3. One role per file

- [x] 3.1 `internal/connectors`: `access.go` and `text.go` split from `manager.go`, no line of code changed
- [x] 3.2 `internal/engine/native`: `wire.go`, `stream.go`, `signin.go` split from `native.go`, no line of code changed
- [x] 3.3 The rows of `AGENTS.md`

## 4. The checks

- [x] 4.1 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the lines of working code other than the `package` and `import` lines of the new files are not above the count before

## 5. Production

- [ ] 5.1 Deploy and verify on the production installation the scenario `The node of the server stays connected under its name`, a text turn and a tool of a connected server
