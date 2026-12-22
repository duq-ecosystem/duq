No task starts before the owner approves the behaviour of `proposal.md` ("Open: the owner decides").

Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written. The decision named is
the one of `design.md`; the number in brackets is the estimate of working lines.

## 1. The draft

- [ ] 1.1 `Pipeline: A list item that has only its marker is left out of the draft`; D-1: the expression, the
  function beside `closeMarks` and its call in `richDraft`; the test is seen to fail with the draft's answer
  `1. **Apple**  \n2.` [10]
- [ ] 1.2 `Pipeline: A draft of a marker alone is the thinking`; D-1, through `Channel.Draft` and the recording bot of
  `draft_test.go`: a rich draft of the thinking alone, then `sendMessageDraft` [0]
- [ ] 1.3 The tests of `closeMarks` and of the drafts of `draft_test.go` stay green (regression tests) [0]

## 2. Checks

- [ ] 2.1 Build, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines and of the linter's violations before and after, for the pull request

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation, in Telegram: `A list is shown while it is written`,
  `Formatting is shown while it is written`, `A draft with an open mark is shown`
- [ ] 3.2 Archive the change: `openspec-archive-change`
