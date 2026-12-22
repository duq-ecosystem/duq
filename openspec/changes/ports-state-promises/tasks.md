No behaviour is added: every test of this change is a regression test of behaviour that works, and passes on its
first run. Each was seen to fail for the reason expected against the slip it guards, made in the working code for
that run alone and taken back.

## 1. The engine port

- [x] 1.1 `Pipeline: A step's tool calls reach the provider one at a time`: the case of `enginetest.Contract`, every
  case in a bubble of `testing/synctest` (D-2); seen to fail with `two calls of the provider ran at once` on the
  engine in memory made to run the calls of a model call at once
- [x] 1.2 The sentence of `engine.Request.Tools` (D-1)

## 2. The identity port

- [x] 2.1 `Pipeline: The identity in memory holds a person who is not the owner`: `identitytest.Identity.Know` and
  the second run of the contract (D-3)
- [x] 2.2 `Pipeline: A person Duq knows who is not the owner is a stranger`: a test of the agent, three rows; seen
  to fail in every row with `known || user.Owner`
- [x] 2.3 The sentence of `identity.Identity.Resolve`

## 3. The edges of the agent's rules

- [x] 3.1 `Pipeline: A start on a finished turn whose answer was not sent keeps the session`: seen to fail with
  `started || !finished`
- [x] 3.2 `Pipeline: A compaction that keeps as many turns as came before summarises all of them`: seen to panic
  with `len(turns) >= keep`
- [x] 3.3 `Empty summary fails the turn` of `context-compaction`: its unit test

## 4. Checks

- [x] 4.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 5. The archive

- [ ] 5.1 Archive the change after the pipeline run of `master` that holds it: every scenario is a `Pipeline:` one
