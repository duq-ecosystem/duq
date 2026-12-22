## 1. The bridge

- [x] 1.1 `Pipeline: A step's tool calls reach the provider one at a time` (`engine-native`, in force):
  `TestTwoCallsTheRuntimeMakesAtOnceReachTheProviderOneAfterTheOther` of `internal/engine/mcpbridge`, in a bubble of
  `testing/synctest`; seen to fail with `two calls of the provider ran at once`; D-1: the turn of a step

## 2. The remote server

- [x] 2.1 Refactor with the tests green (D-2): `pending` and `nextID` go, one call in flight
- [x] 2.2 `Pipeline: Each tool call of a served step returns the result of its own tool` and `Pipeline: The caller's
  provider is given one tool call at a time`: `TestForwardsToolListingsAndCalls`, a
  regression test; the test of a served step that calls two tools at once is deleted

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. The archive

- [ ] 4.1 Archive the change after the pipeline run of `master` that holds it: every scenario is a `Pipeline:` one
