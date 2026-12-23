## 1. One way to tell the model

- [x] 1.1 `Pipeline: Sending a new message clears the old card and tells the model the owner did not answer`: the
  test asks for the line as a user message before the owner's message and fails, the model being given one
  message; the fold of `approval.decided` tells it by `state.tell`; `turn.unanswered` and its loop in `messageSeen`
  are deleted
- [x] 1.2 The test of two approvals closed before a command of the messenger asks for two such messages in the
  order of the approvals, before the message with the command's mark

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
