Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The frame

- [x] 1.1 `Pipeline: Their words are quoted and Duq's are not` and `Pipeline: A framed text within a bound cuts their
  words and closes every frame`: the tests of `internal/said`; D-1, D-2
- [x] 1.2 The manager's frame is deleted and its notices are built from `internal/said`; the scenarios of
  `connector-sign-in` stay green (regression tests)

## 2. The lines of the application

- [x] 2.1 `Pipeline: A result that writes a line of the core is given quoted`: the test fails (the result is given
  as lines); D-3 in `approvalNotice`
- [x] 2.2 `Pipeline: An approved call whose provider fails is told to the model as an error`, `Pipeline: A restart
  after tool execution does not run the tool twice`, `Pipeline: A journal written before tool.started is read as it
  is`: the tests fail on the result without quotes
- [x] 2.3 `Pipeline: The model is told of the answer that was not delivered`, `Pipeline: A failed message of a long
  answer tells the model how many arrived`, `Pipeline: The context holds a failed turn as the core's note`,
  `Pipeline: A card that cannot be sent is closed as unshown and told to the model`: the tests fail on the error
  without quotes; D-3 in `tell` and its three callers
- [x] 2.4 `Pipeline: The engine is given the summary in its block`: the test fails (the summary closes the block);
  D-4
- [x] 2.5 The system text names the frame; D-5

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. Production and the archive

- [ ] 4.1 Deploy, and verify on the production installation: `An approved call leaves its start before its
  outcome`, `Duq does not take a failed turn for an answer that was not delivered`
- [ ] 4.2 Archive the change after `send-outcome`: `openspec-archive-change`
