Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The refresh

- [x] 1.1 `Pipeline: A refresh of a connector that is not connected asks its server nothing`:
  `TestARefreshOfAConnectorThatIsNotConnectedAsksItsServerNothing` fails (the server is asked, `x` is kept);
  `pending`, read by `List` and by `Refresh`
- [x] 1.2 `Pipeline: A refresh names the tools it left out`: `TestARefreshNamesTheToolsItLeftOut` fails (the text
  ends with `gone y.`); `keepTools` and `leftOut`, called by `connected` and by `Refresh`, whose copy of the tail is
  deleted
- [x] 1.3 A key of several words or with a line break is answered with the usage of `/key` and nothing is kept: two
  rows of `TestAnUnknownFormGetsTheUsage`, regression tests of `A form the command does not know SHALL be answered
  with its usage`, green on their first run
- [x] 1.4 The comment of `Dependencies.SignIns` says what the type holds

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
