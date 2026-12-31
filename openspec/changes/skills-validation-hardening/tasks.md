## Implementation

- [x] Add failing Canon TDD tests in `internal/skills/skills_test.go`, `internal/skills/tools/tools_test.go`, and `web/src/App.test.tsx`.
- [x] Harden `internal/skills/skills.go` for bare `\r`, block scalars, frontmatter UTF-8/NUL checks, control characters in descriptions and reference paths, and case-insensitive `scripts/` rejection.
- [x] Update `cardDelete` in `internal/skills/tools/tools.go` to check `store.Get` before returning a delete approval card.
- [x] Update `web/src/SkillsScreens.tsx` with stable reference row IDs, retryable `GetSkill` load error state, and `"Saved"` notice clearing on edits.
- [x] Run OpenSpec validation, Go unit/integration tests, `golangci-lint`, `govulncheck`, web build (to `/tmp/duq-web-dist`), and web coverage tests.

## Production verification

- [ ] Verify deployed fix on live production duqcore stack
