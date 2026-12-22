## Why

Three tests of the engine packages run a case that a row of the table beside them already runs: the two tests of a
step's time limit and of its caller's end (`internal/engine/step`), and the test of a token pasted as two rows
(`internal/engine/claude`). A case tested twice is read twice and changed twice.

## What Changes

- `internal/engine/step/step_test.go`: the two tests are the two rows of the table; each row has its scenario's
  title as its name and also asserts that the error is not the error of the other end.
- `internal/engine/claude/signin_test.go`: the test of a token pasted as two rows is the row
  `token_broken_by_white_space`, whose answer now holds the two spaces of the pasted rows; the scenario's title
  stands beside the row.

No working code changes: its line count stays as it is. Tests: 38 lines fewer.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: a case is tested once.

## Impact

Code: the two test files above. Stored: nothing. Dependencies: none.

Deliberately absent: `processtest.presenting` and the two `http.Client` of the native adapter, looked at after pull
request 199: each is what its one duty needs. The pair `New`/`newEngine` of the two adapters of a runtime, which
goes when the listener of the bridge comes through `process.Kept`: `kept.go` is under another change.
