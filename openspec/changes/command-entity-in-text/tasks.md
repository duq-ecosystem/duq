## 1. The entity of a command

- [x] 1.1 A message whose `bot_command` entity at offset 0 is longer than its text, or has no length, ends `Receive`
  and `Paired` with an error that names the message, after one `getUpdates` and with nothing handed over: the test
  fails (the message is handed over without a command), then passes with the error of `command`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
