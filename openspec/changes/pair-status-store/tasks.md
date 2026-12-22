Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The status

- [x] 1.1 `Pipeline: Pairing status on a database nothing has prepared`: the test, `cmd/duq/pair_test.go`, fails
  with the exit status 2 and the identity's error; D-1: `paired` calls `withStore`
- [x] 1.2 Refactoring, the tests green: `openDatabase` is folded into `openStore`
- [x] 1.3 `Pipeline: Pairing status without an owner`, `Pipeline: Pairing status reports an error` and
  `Pipeline: An interrupted pairing status ends as an interruption` stay green (regression tests)

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change after `pipeline-trust`: `openspec-archive-change`
