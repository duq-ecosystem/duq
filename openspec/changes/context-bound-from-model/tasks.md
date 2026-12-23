Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The bound from the model

- [x] 1.1 `Pipeline: One rule compares an adapter's text with its bound`: `adapter.Window`,
  `adapter.Window.RequestBytes`, the fields `Text` and `RequestBytes` and the method `adapter.Adapter.Fits` (D-2, D-3)
- [x] 1.2 `Pipeline: An engine adapter measures a context against its one request`: the three adapters declare `Text`
  and `RequestBytes`, `claude` counts the system text; their functions `Fits` and the constants `requestBytes` of
  `claude` and `native` go (D-3)
- [x] 1.3 `Pipeline: A model without a window stops the core` and `Pipeline: The shipped table gives every engine its
  measure`: `models.Table` with `Levels` and `Windows`, `models.json` with the windows of the design, `fits` of
  `cmd/duq` (D-1, D-4)
- [x] 1.4 `docs/architecture.md` (`A-22`) and the rows of `AGENTS.md`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 On the production installation, on `claude` and on `native`: a conversation whose context is over 150,000
  bytes and under the bound of its engine is answered with no new `context.compacted`
- [ ] 3.2 Archive the change after `context-fits-request`: `openspec-archive-change`
