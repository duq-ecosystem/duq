## 1. The note of a failed turn

- [x] 1.1 Test `Pipeline: The context holds a failed turn as the core's note`, seen failing: the context held
  `Turn failed: …` as a message of the assistant
- [x] 1.2 D-1: `state.finish`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 `Duq does not take a failed turn for an answer that was not delivered`
