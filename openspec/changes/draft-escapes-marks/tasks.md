Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for the
reason expected, then only the code that passes it and every earlier test is written.

## 1. The set of marks

- [x] 1.1 `Pipeline: A character that writes no mark is shown as it is`: the test fails (a backslash before the
  comma); D-1 in `marks`
- [x] 1.2 `Pipeline: No prefix of an answer drafts an unfinished construct` and the other scenarios of the
  requirement stay green

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and on the production installation, of `A paragraph being written shows no backslash`: the
  final message shows no backslash, and the draft shows none in its thinking part
- [x] 3.1.1 Of 3.1: the same scenario: the answer's own part of the draft: seen on production on 23.12 on `native`,
  sixteen states of the draft, no backslash in any
- [ ] 3.2 Archive the change after `send-outcome`: `openspec-archive-change`
