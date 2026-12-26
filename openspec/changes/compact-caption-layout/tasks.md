## 1. Specification & Red Tests

- [x] 1.1 Validate `compact-caption-layout` with `openspec validate compact-caption-layout --strict`
- [x] 1.2 Update `internal/channel/telegram/draft_test.go` with failing test for the two-line `<tg-thinking>Compacting context</tg-thinking>\n\n<status>` layout

## 2. Implementation & Verification

- [x] 2.1 Implement the two-line `<tg-thinking>Compacting context</tg-thinking>\n\n<status>` layout in `internal/channel/telegram/draft.go`
- [x] 2.2 Pass `golangci-lint`, `-race` unit tests, `test/specs`, CI/CD, and zero-token direct Bot API verification on prod
