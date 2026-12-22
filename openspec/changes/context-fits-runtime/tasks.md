Each task of sections 2 and 3 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The measurement

- [ ] 1.1 On the production installation, engine `antigravity`, read from the runtime's own record of two prompts of
  a fresh session, one a little under 192,000 bytes and one above it: the bytes Duq sent, the bytes the model was
  given, and whether the bytes of several blocks are counted together. Write the figures and the version of the CLI
  into `What was measured` of `design.md`. A bound counted otherwise than D-2 says: stop and report

## 2. The adapter

- [ ] 2.1 `Pipeline: An adapter says whether its runtime carries a call`: `Adapter.Carries` in
  `internal/engine/adapter`; `promptLimit` and `carries` in `internal/engine/antigravity`, declared in `Adapter()`

## 3. The agent

- [ ] 3.1 `Pipeline: A context the runtime does not carry is compacted`: `Limits.Carries`, the second cause in
  `turns.compact`
- [ ] 3.2 `Pipeline: A context still not carried is compacted again`: the loop of `turns.compact`, which appends
  each `context.compacted`
- [ ] 3.3 `Pipeline: A summarising call carries the oldest turns the runtime carries`: `state.summarising`
- [ ] 3.4 `Pipeline: A turn larger than the runtime takes fails`
- [ ] 3.5 `Pipeline: An oldest turn larger than the runtime takes fails the turn`
- [ ] 3.6 `Pipeline: An engine that names no bound is compacted by tokens alone` stays green (a regression test)
- [ ] 3.7 `cmd/duq/core.go` gives the adapter's `Carries` in `agent.Limits`; the row of `internal/engine/adapter`
  in `AGENTS.md` names it

## 4. Checks

- [ ] 4.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 5. Production and the archive

- [ ] 5.1 Deploy, and verify on the production installation: `The latest message reaches the model in a fresh
  session of a long conversation`
- [ ] 5.2 Archive the change: `openspec-archive-change`
