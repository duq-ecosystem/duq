Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The notice

- [x] 1.1 `Pipeline: The model is told of the answer that was not delivered`: the test asserts the session `s1` of
  the call for `two`, and fails on the empty session; D-1: `state.tell` no longer ends the session
- [x] 1.2 `Pipeline: A card that cannot be sent is closed as unshown and told to the model`: the reply that calls
  `delete_note` names the session `s1`, and the test asserts it of the call for `two`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change after `core-survives`: `openspec-archive-change`
