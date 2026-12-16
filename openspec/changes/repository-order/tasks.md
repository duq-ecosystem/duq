## 1. Table of models

- [x] 1.1 Move the check of `test/models` to `internal/models/models_test.go` (package `models_test`) reading the table with `models.Load`; see it fail to compile
- [x] 1.2 Move `models.json` to `internal/models/`, embed it there, add `Load`; remove `Models` from `embed.go`; `cmd/duq` calls `models.Load`
- [x] 1.3 Delete `test/models`

## 2. Configuration

- [x] 2.1 Rename `.golangci.yml` to `.golangci.yaml`; remove the path exclusion of `internal/gen/` if the linter still reports nothing without it
- [x] 2.2 Remove the `breaking.ignore_only` block of `buf.yaml`
- [x] 2.3 Remove the commented examples from `openspec/config.yaml`

## 3. Tests

- [x] 3.1 `test/compose` reads `.env.example` from `duq.EnvExample` instead of from disk
- [x] 3.2 Rename `test/e2e/install_test.go` to `node_install_test.go`, `duq_install_test.go` to `core_install_test.go`, `world_test.go` to `core_env_test.go`, `healthcheck_test.go` to `core_healthcheck_test.go`, `login_test.go` to `core_login_test.go`

## 4. Documents

- [x] 4.1 `docs/architecture.md`: `A-2` and `A-3` state what the code does for `internal/credentials/postgres` and `internal/models`
- [x] 4.2 `docs/capabilities.md`: no `DRAFT` mark; order numbers 4, 5, 6 for `context-compaction`, `engine-native`, `engine-claude`
- [x] 4.3 `AGENTS.md`: the repository map matches the tree
- [x] 4.4 Add `CONTRIBUTING.md` from the workflow and boundaries of `AGENTS.md`; `README.md` sends contributors to it
- [x] 4.5 Add `SECURITY.md`: the supported version and private reporting through GitHub; `AGENTS.md` maps both files

## 5. Verification

- [x] 5.1 Build, linter, Buf lint, OpenSpec validation and all tests pass
