## 1. Tests

- [x] 1.1 `format`: the text and entities of every scenario of `formatted-answers`, offsets in UTF-16 code units
- [x] 1.2 `format`: nesting by the Bot API's rules (code inside bold, a link inside a quotation, nested quotations)
- [x] 1.3 `split`: the scenarios of `Long answers are split`, an entity wholly in the second part rebased

## 2. Code

- [x] 2.1 `go.mod`: `github.com/yuin/goldmark` v1.8.8; `.golangci.yaml` and `A-3`: goldmark only in
      `internal/channel/telegram` (D-3)
- [x] 2.2 `internal/channel/telegram/markdown.go`: `format` (D-4, D-5, D-6) and `split` (D-7)
- [x] 2.3 `internal/channel/telegram/telegram.go`: `send` sends each part with its entities, no `parse_mode`; the old
      `Split` removed (D-2, D-8)
- [x] 2.4 `internal/channel/channel.go`: the comment of `Send` (D-1)
- [x] 2.5 `AGENTS.md`, `docs/capabilities.md`: the row of `internal/channel/telegram`, the row of `formatted-answers`

## 3. Checks

- [x] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 3.2 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production (by a person in the real Telegram)

- [ ] 4.1 Every scenario of `formatted-answers`
- [ ] 4.2 The scenarios `Owner text gets an answer`, `A code block cut by a split is a code block in both messages`
      and `A bold line cut by a split is bold in both messages`
