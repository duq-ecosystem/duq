# Tasks: skills-approval-gate

- [x] Mark `skill_save` and `skill_delete` as `Consequences: true` with pre-validating `Card` callbacks in `internal/skills/tools/tools.go` and update `internal/persona/agent.md` within `MaxAgentBytes = 3600`
- [x] Update and expand TDD unit and `approval.Gate` tests (`-race`) in `internal/skills/tools/tools_test.go`, `internal/persona/persona_test.go`, and `cmd/duq/client_skills_test.go`
- [x] Pass `openspec validate --all --strict`, `go test -short -race -count=1 ./...`, and `golangci-lint run`, then open PR (`improve`, CI/CD `<= 3m` with `Before` / `After` stated) and merge to `master`

## Production verification

- [ ] Verify live production deployment (`<= 3m`, `skill_save` and `skill_delete` request owner approval cards via `approval.Gate` while `skill_list` and `skill_read` run read-only per `A-12` / `A-13`), archive `openspec/changes/skills-approval-gate/`, and return `DUQ-17` to `in_review` (`waiting_on="owner"`)
