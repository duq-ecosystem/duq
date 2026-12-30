# Tasks: isolated-owner-triggers

- [x] Route personal owner triggers (default DM and owner private DM topics) to isolated `"trigger:<id>"` sessions in `internal/agent/trigger.go`, mark `"trigger:*"` as owner sessions with stored owner language fallback in `internal/agent/events.go` and `internal/agent/context.go`, and document `"trigger:<id>"` inspection in `internal/agent/lookback.go`
- [x] Add TDD unit tests (`-race`) verifying personal trigger isolation from `"main"` and `"topic:*"`, non-joining of concurrent `"main"` messages, approval continuation inside `"trigger:<id>"`, and on-demand `journal` lookback from `"main"`
- [x] Pass `openspec validate --all --strict`, `go test -short -race -count=1 ./...`, and `golangci-lint run`, then open PR (`fix`, CI/CD `<= 3m` with `Before` / `After` stated) and merge to `master`

## Production verification

- [ ] Verify live production deployment (`<= 3m`, personal trigger executes in `"trigger:<id>"` without polluting `"main"` and `"main"` retrieves its details via `journal` per `A-13`), archive `openspec/changes/isolated-owner-triggers/`, and return `DUQ-65` to `in_review` (`waiting_on="owner"`)
