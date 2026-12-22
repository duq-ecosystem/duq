## Why

"Print the error that ends a program, on one line" is written in each of the two composition roots, and the two
disagree.

- `cmd/duq` prints `duq: <error>` with each run of the error's white space told as one space: an error may span
  several lines, as the database driver's does.
- `cmd/duq-node` prints `duq-node: <error>` as the error is. An error of several lines is several lines of the
  node's standard error, where `foundation` and `node-link` promise one.
- The same rule is written a third time in the tests of `cmd/duq`: "the status, one line that begins with `duq: `
  and names X" is spelled out in fourteen places, with `strings.HasPrefix`, `strings.Count` and `strings.HasSuffix`
  each time.
- `run` of `cmd/duq` compares its error with `nil` twice, the success last, because the printing and the status are
  told in one breath.

`AGENTS.md`: each constant has exactly one source; write the minimum code that satisfies the spec.

## What Changes

- The line of a program's error is one function, `programs.TellError`, of the package both programs already import
  for what they agree on. Both `run` call it. `duq-node` now tells an error of several lines on one line.
- `run` of `cmd/duq` returns 0 first; what is left decides the status and whether the error is told.
- The tests of `cmd/duq` read the error a run told through one helper, `told`: the standard error without `duq: `
  when it is the one line `TellError` writes, nothing otherwise. The fourteen copies of the check go.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: an error that ends `duq` or `duq-node` is one line, whatever lines the error has.

## Requirements of open changes this change builds on

None: the requirement is added, and no open change adds one of its name.

## Impact

Code: `internal/programs/programs.go` (`TellError`), `cmd/duq/main.go` (`run`), `cmd/duq-node/main.go` (`run`), the
tests of `cmd/duq` (`told`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No change of an exit status, of a silent error, or of the text of any error.
- No shared type of an error with a status: `duq-node` ends with 1 alone, and `codedError` stays in `cmd/duq`.
- No change of the tests of `cmd/duq-node` and of `test/integration`, which read their own program's standard error
  in two and three places.
