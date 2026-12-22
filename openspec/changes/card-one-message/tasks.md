Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The card

- [x] 1.1 `Pipeline: A card whose arguments do not fit is one message that says how much is not shown`: the test
  fails (two `sendRichMessage`, the identifier of the second); D-1, D-2, D-3 in `approvalCard` and `SendApproval`
- [x] 1.2 `Pipeline: A cut of a card's arguments never falls inside a surrogate pair`: a row of the same test
- [x] 1.3 `Pipeline: A card whose description leaves no room shows no arguments`: a row of the same test
- [x] 1.4 `Pipeline: A card whose arguments fit shows them whole` stays green (a regression test,
  `TestSendApprovalPostsOneCardWithInlineButtons`)
- [x] 1.5 The comment of `SendApproval` in `internal/channel/channel.go` promises one message

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation: `The owner reads a card of one message`
- [ ] 3.2 Archive the change: `openspec-archive-change`
