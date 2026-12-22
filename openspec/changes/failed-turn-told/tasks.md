## 1. The note of a failed turn

- [x] 1.1 Test `Pipeline: The context holds a failed turn as the core's note`, seen failing: the context held
  `Turn failed: …` as a message of the assistant
- [x] 1.2 D-1: `state.finish`
- [x] 1.3 D-4: the test expects `failed before it produced an answer` and `instead of an answer`, seen failing on the
  note that said `and no answer`; `state.finish`
- [x] 1.4 D-5: the tests expect `The core sends the owner` and `[undelivered: <k> of the messages of the answer above,
  or of the text sent instead of one, reached the owner before the send failed: <error>]`, seen failing on `The owner
  was sent` and `[undelivered answer: …]`; `state.finish`, `state.undelivered`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 `Duq does not take a failed turn for an answer that was not delivered`
