Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The line of an error

- [x] 1.1 `Pipeline: An error of several lines is told on one line`: `TestAnErrorOfSeveralLinesIsToldOnOneLine` of
  `internal/programs` fails (no `TellError`); `programs.TellError`
- [x] 1.2 `Pipeline: Every wrong variable of the core is told on one line` stays green (a regression test,
  `TestEveryWrongVariableOfTheCoreIsNamedInOneError`): `run` of `cmd/duq` and of `cmd/duq-node` call `TellError`,
  and `run` of `cmd/duq` returns 0 first
- [x] 1.3 Refactor with the tests green: the tests of `cmd/duq` read the error through `told`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 A pipeline run verifies both scenarios; archive the change: `openspec-archive-change`
