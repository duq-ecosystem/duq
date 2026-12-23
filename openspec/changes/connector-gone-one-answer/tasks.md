## 1. One answer for a connector that is gone

- [x] 1.1 `unlessGone`; `on` gives its action a kept connector; `connect` reads the store itself
- [x] 1.2 The branches on `found` and `notConnected` go from `SetTools`, `Remove`, the command `key`, the two cards
  and `call`
- [x] 1.3 The tests of `internal/connectors/manager` pass unchanged

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines before and after, for the pull request

## 3. Archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
