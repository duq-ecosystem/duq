The change alters no behaviour: its two scenarios are regression tests that exist and pass before the code, and the
code is a refactoring with them green.

## 1. The place of a sign-in

- [x] 1.1 `Pipeline: The status of a runtime's sign-in opens no database`: `TestTheSignInOfARuntimeNeedsNoDatabase`
  names the scenario and stays green (a regression test)
- [x] 1.2 `Pipeline: The status of a sign-in kept in the store reads the store`:
  `TestTheSignInOfAnEngineWithoutARuntimeIsKeptInTheStore` names the scenario and stays green (a regression test)
- [x] 1.3 Refactor with the tests green: `keptInStore`, read by `credentials` and by `configuredEngine` (D-1)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
