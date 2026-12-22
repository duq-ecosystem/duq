Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The line of an error

- [x] 1.1 `Pipeline: An error of several lines ends the node with one line`:
  `TestAnErrorOfSeveralLinesEndsTheNodeWithOneLine` fails (the line break and the tab are printed); D-1:
  `programs.ErrorLine`, printed by `run` of `cmd/duq-node`
- [x] 1.2 `Pipeline: An error of several lines ends the core with one line`:
  `TestAnErrorOfSeveralLinesEndsTheCoreWithOneLine` (a regression test)
- [x] 1.3 Refactor with the tests green: `run` of `cmd/duq` prints `programs.ErrorLine` and returns 0 first (D-2)

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
