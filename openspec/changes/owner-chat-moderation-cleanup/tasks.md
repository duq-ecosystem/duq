## 1. Owner-Only Chat Moderation Actions & Dead-Code Cleanup

- [x] 1.1 Gate `edit`, `pin`, `unpin`, and `delete` in `internal/agent/rich.go` on `target.isOwner` (`isOwnerTurn`), adding failing-first unit/pipeline tests in `internal/agent/rich_test.go` and `internal/agent/group_test.go`.
- [x] 1.2 Remove unused `skillstools.ReadOnlyTools` from `internal/skills/tools/tools.go`, update `internal/skills/tools/tools_test.go` and `AGENTS.md`, and pass `golangci-lint`, `go test -race`, and `gremlins` diff mutation checks.

## Production verification

- [ ] 2.1 Deploy to production (`CI/CD <= 3m`) and verify `duqcore-duq-1` health on the new revision.
