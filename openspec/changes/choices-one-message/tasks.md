Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The text with choices

- [x] 1.1 `Pipeline: A text with choices that does not fit is one message that says how much is not shown`: the test
  fails (two `sendRichMessage`); D-1, D-3 in `SendChoices`, D-2 as `fit` in `cut.go`
- [x] 1.2 `Pipeline: A cut of a text with choices never falls inside a surrogate pair`: a row of the same test
- [x] 1.3 `Pipeline: Telegram sends the choices as one row of inline buttons` stays green (a regression test,
  `TestSendChoicesSendsOneMessageWithOneRowOfButtons`)
- [x] 1.4 Refactor with the tests green: `approvalCard` calls `fit` and the tests of a card stay green; `send` takes
  one message and its loop is deleted

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: `The owner reads the engines offered in one message`
- [ ] 3.2 Archive the change: `openspec-archive-change`
