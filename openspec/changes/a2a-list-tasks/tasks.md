## 1. Tests (TDD Red)

- [x] 1.1 Validate `openspec/changes/a2a-list-tasks` with `openspec validate --all --strict`.
- [x] 1.2 Update `internal/connectors/a2a/a2a_test.go`, `internal/connectors/manager/a2a_test.go`, and `internal/connectors/manager/provider_test.go` to require read-only `list_tasks` (filtering by `status`, `context_id`, `limit`, and invalid argument handling) and task `metadata` in `list_tasks`/`get_task`, and observe the tests fail.

## 2. Implementation (TDD Green)

- [x] 2.1 Implement `list_tasks` (`ReadOnly: true`) and updated tool descriptions in `internal/connectors/a2a/session.go` and preserve `Task.Metadata` in `internal/connectors/a2a/stream.go`, keeping `internal/persona/` untouched.
- [x] 2.2 Update `AGENTS.md` table entry for `internal/connectors/a2a` and pass `go test -race ./...`, `test/specs`, `golangci-lint`, `govulncheck`, and `openspec validate --all --strict`.
