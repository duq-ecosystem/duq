## Structure

No working code changes.

- **`step_test.go`**. The table of `step.Timed` over a step that never ends has two rows, the caller's context
  ending first and the time limit ending first. Its stop fails, and its error is a part of the returned error, which
  shows that the stop ran: what the two removed tests showed with a flag. Each row asserts the error of its end and
  the absence of the other's, which the removed test of the caller's end asserted. The rows are named by the
  scenarios `Pipeline: A step whose caller is gone ends with the caller's error` and `Pipeline: A step that outlasts
  its time limit is the timeout`; the table keeps `Pipeline: A step that fails after its context ended returns the
  context's error`.
- **`signin_test.go`**. The row `token_broken_by_white_space` gives the answer of a token broken by two spaces, a
  carriage return, a newline and a tab, and asserts what the removed test asserted: the whole token kept and the CLI
  started once with it. The comment of the scenario `Pipeline: A token pasted as two rows in bracketed paste is kept
  whole` stands beside the row.

## Decisions

- **D-1** No scenario loses its test: each title is the name of a row or a comment beside it.
