## Why

The two programs each write the rule "an error that ends the program is printed to standard error, and the exit
status is returned", and the two writings differ. `duq` folds the error to one line, since an error may span several
lines, as the database driver's does. `duq-node` prints the error as it is: an error of several lines ends the node
with several lines, where `foundation` says of the node, in three requirements, "one line `duq-node: <error>`".

It is one rule in two implementations, and the second one lacks half of the rule.

## What Changes

- The line a program ends with on an error is one function, `programs.ErrorLine`, in the package both programs
  import for what they agree on. `run` of `cmd/duq` and `run` of `cmd/duq-node` print what it returns.
- `duq-node` ends with one line on an error of several lines: each run of white space of the error, a line break
  included, is one space. `duq` prints what it printed.
- `run` of `cmd/duq` returns 0 before it reads anything of an error; the two checks of `err` around the print go.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: the error that ends a program is one line, for both programs.

## Requirements of open changes this change builds on

None: the requirement is added, and no open change adds one of its name or changes `run` of either program.

## Impact

Code: `internal/programs/programs.go` (`ErrorLine`), `cmd/duq/main.go` (`run`), `cmd/duq-node/main.go` (`run`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No change of the exit statuses, of `codedError`, or of the errors that are not printed.
- No change of a log line: only the line of the error that ends a program is folded.
- No helper of the tests that checks "status 1 and one line that begins with `duq:`": the tests of `cmd/duq` that
  write that check out are not changed here.
