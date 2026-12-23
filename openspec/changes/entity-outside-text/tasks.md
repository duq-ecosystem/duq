# Tasks: entity-outside-text

- [x] Create OpenSpec change `entity-outside-text` and validate with `openspec validate --all --strict`
- [x] Update `command`, `take`, and `Paired` in `internal/channel/telegram/{receive,pairing}.go`
- [x] Update `internal/channel/telegram/telegram_test.go` to cover out-of-range entities (lengths 9, 0, -1) and `accept` error stopping `Receive`
- [x] Verify `go test -short -race -count=1 ./internal/channel/...`, `golangci-lint run`, and `openspec validate --all --strict`
