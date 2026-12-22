Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The text of a prompt

- [x] 1.1 `Pipeline: Messages in a row are given apart`: `TestUserMessagesInARowAreGivenApart` fails (`Prompt` gives
  the texts, not one text); `Prompt` joins its parts by an empty line
- [x] 1.2 `Pipeline: The summary, the history and the message are given apart` and `Pipeline: A fresh session is
  given the history and a kept one only the new messages`: the tests of `transcript` hold the one text with the
  empty lines after the summary and the history block
- [x] 1.3 `claude` and `antigravity` send the one text as the one text block of the user message; the loop of `send`
  and the function `blocks` are deleted; the replayed prompts of `antigravity` hold one block

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
