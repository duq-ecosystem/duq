Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written.

## 1. The runner

- [x] 1.1 `Pipeline: A command's reply the stop cut short is not logged`: the test fails (the log holds the error
  `reply not sent`); D-1, D-2
- [x] 1.2 `Pipeline: A command the stop made fail is neither logged nor told`: the test fails (the log holds the
  error `command failed`); D-1
- [x] 1.3 `Pipeline: A command's reply that fails in an ended context of its own is logged while the core runs`,
  `Pipeline: A stranger's reply the stop cut short is logged`, and the tests of the three replies
  that cannot be sent and of a command that fails stay green (regression tests)
- [x] 1.4 `Pipeline: A card whose close the stop cut short is closed by the next core`: the test fails (the log holds
  the error `approval card not closed`); D-1. `Pipeline: A card that cannot be edited is closed by the owner's next
  message` stays green (regression test)

## 2. Checks

- [x] 2.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production

- [ ] 3.1 Deploy, and verify on the production installation: `A restart in the middle of a command logs no error`

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`, after `commands-are-inputs`
