Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. What New refuses

- [x] 1.1 `Pipeline: Two channels of one name are refused`: a row of `TestNewRefusesWhatTheAgentCannotRunOn` fails
  (`New` returns an agent); `byName`, called for the channels
- [x] 1.2 `Pipeline: An agent is not built on a default channel without approvals`: the row fails by the text
  without `agent: `; the prefix
- [x] 1.3 `Pipeline: Two commands of one name are refused` stays green (a regression test): `New` calls `byName` for
  the commands, and its own loop is deleted

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 A pipeline run verifies the scenarios; archive the change: `openspec-archive-change`
