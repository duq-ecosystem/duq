## Why

Five tests of `test/compose` suppress the linter `paralleltest` with the reason "the tests of test/compose share the
machine's one Docker", while three tests of the same package run with `t.Parallel()` on that Docker. The reason is
not true: every one of the five takes a Compose project, ports and directories of its own.

## What Changes

The five tests call `t.Parallel()`, and the suppressions are removed.

## Capabilities

No requirement changes: the change declares no delta (`skip_specs`).

## Impact

Code: `test/compose/install_test.go`, `test/compose/project_test.go`. Stored: nothing. Dependencies: none.
