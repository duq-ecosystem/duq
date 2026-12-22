Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written. The decision named is
the one of `design.md`; the number in brackets is the count of working lines.

## 1. The draft

- [x] 1.1 `Pipeline: A list item that has only its marker is left out of the draft`; D-1: `blockOpeners`,
  `withoutOpeners` and their call in `closeMarks`; the test was seen to fail with the draft's answer
  `1. **Apple**  \n2.` [10]
- [x] 1.2 `Pipeline: A draft of a marker alone is the thinking`; D-1, through `Channel.Draft` and the recording bot of
  `draft_test.go`: a rich draft of the thinking alone, then `sendMessageDraft`; seen to fail with `\n\n- ` after
  the thinking and a `sendRichMessageDraft` [0]
- [x] 1.3 `Pipeline: No prefix of an answer drafts a block of only its openers`; D-1: every prefix of seven answers;
  seen to fail on 60 prefixes [0]
- [x] 1.4 The tests of `closeMarks` and of the drafts of `draft_test.go` stay green (regression tests) [0]

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, govulncheck, `openspec validate --all --strict`;
  the count of working lines and of the linter's violations before and after, for the pull request

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation, in Telegram: `A long list is shown while it is
  written`, `An answer that begins with a code block is shown while it is written`, `Formatting is shown while it is
  written`, `A draft with an open mark is shown`
- [ ] 3.2 Archive the change: `openspec-archive-change`
