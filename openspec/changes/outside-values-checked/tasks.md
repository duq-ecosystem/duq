Each task of sections 1 and 2 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The tool call index

- [x] 1.1 The documentation of `index` read and quoted in the design, before the code
- [x] 1.2 `Pipeline: A tool call index past the next free one fails the step`: a row of
  `TestAStepEndsWithTheErrorOfItsAnswer` fails (the stream ends early, the slice was grown); D-1 in `mergeToolCalls`
- [x] 1.3 `Pipeline: A negative tool call index fails the step`: the row takes the one text
- [x] 1.4 `Pipeline: The pieces of two tool calls that interleave make two calls` and the pieces of one call under
  one index stay green (regression tests)

## 2. The kept sign-in

- [x] 2.1 `Pipeline: A session given a kept sign-in without a token ends with Duq's error`: the test fails by the
  nil dereference; D-2: `keptGrant`, called by `handler`
- [x] 2.2 `Pipeline: A renewal that reads a kept sign-in without a token ends with Duq's error`: the test fails with
  the error of `oauth2`; D-2: `keptGrant`, called by `keeping.Token`
- [x] 2.3 `Pipeline: A kept sign-in without a refresh token gives its token` (a regression test)

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. Production and the archive

- [ ] 4.1 Deploy, and verify on the production installation: `Two tools of one answer run on the native engine`
- [ ] 4.2 Archive the change: `openspec-archive-change`
