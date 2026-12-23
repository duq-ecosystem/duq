Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to
fail for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The rule in the application

- [x] 1.1 `Pipeline: A context over the engine's request is compacted before the call`: the test fails with a request
  of five messages larger than the engine's request and no compaction; `Parts.Fits`, `turns.fit`, the measure in
  `state.summarising`
- [x] 1.2 `Pipeline: A context far over the engine's request is compacted until it fits`
- [x] 1.3 `Pipeline: A turn larger than the engine's request fails the turn`
- [x] 1.4 Delete `state.size`, `state.full`, `agent.Limits`; the tests of the earlier scenarios state the bound by a
  measure in place of token counts

## 2. The bound of each engine

- [x] 2.1 `Pipeline: An engine adapter measures a context against its one request`: `adapter.Adapter.Fits`, and
  `Fits` with `requestBytes` in `antigravity`, `claude` and `native`
- [x] 2.2 `cmd/duq` gives the application the measure of the engine it runs on; `DUQ_CONTEXT_LIMIT` is deleted from
  `config`, `deploy/.env.example` and `deploy/compose.yaml`

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. Production and the archive

- [x] 4.1 `Latest message reaches the model in a conversation larger than one request`: on the production
  installation, whose context is over the bound
- [ ] 4.2 Archive the change: `openspec-archive-change`
