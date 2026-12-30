# Tasks: skills

- [x] Create migration `internal/migrations/0025_skills.sql` (empty `skills` table) and `internal/skills` port (`Skill`, `Summary`, `Store`, `Prepare`, `ResolveReference`) with Agent Skills validation and unit tests
- [x] Implement `internal/skills/skillstest` (`Memory` + `Contract`), `internal/skills/postgres` (`Store`), and `test/integration/skills_test.go`
- [x] Implement `internal/skills/tools` (`Tools` and `ReadOnlyTools` for `skill_save`, `skill_list`, `skill_read`, `skill_delete` with 100% static descriptions and `Solve -> Verify -> Distill` guidance), concise `internal/persona/agent.md` guidance (`<= 3600` B), and `cmd/duq` wiring into `Gate` and `ExternalGate`
- [x] Extend `proto/duq/client/v1/client.proto`, regenerate `internal/gen` and `web/src/gen`, implement `client.SkillActions` + `cmd/duq/client_skills.go`, and build Mini App `SkillsScreens.tsx` + `vitest` tests
- [x] Pass `openspec validate --all --strict`, `go test -race ./...`, `golangci-lint run`, `(cd web && npm test && npm run build)`, PR CI (`<= 3m`), and merge to `master`

## Production verification

- [ ] Verify on live production (`A-13`): create a multi-step skill with `references/` via `skill_save`, fire a topic-bound trigger (`trigger_create`) that reads `skill_read` inside `group:telegram:<chat>/topic/<id>`, verify follow-up message in that topic session, clean up test artifacts, and archive OpenSpec change
