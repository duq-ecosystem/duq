## Why

Five tests of `test/compose` suppress the linter `paralleltest` with the reason "the tests of test/compose share the
machine's one Docker", while three tests of the same package run with `t.Parallel()` on that Docker. The reason is
not true: every one of the five takes a Compose project, ports and directories of its own.

What the five did do, unsaid, was run first: a test that is not parallel ends before a parallel one begins, and their
stacks pulled the image of Postgres. `TestACopyInterruptedWhileItsContainerIsCreatedLeavesNoContainer` leaned on
that order: its proxy took the daemon's 404 to `docker create` of an image it has not, which `docker` answers by
pulling the image and asking again, for a failure. The first run of the merge queue with the five in parallel showed
it.

## What Changes

- The five tests call `t.Parallel()`, and the suppressions are removed.
- The proxy of the copy test gives the client the daemon's answer to a `docker create` that created no container,
  and interrupts the copy at the one that did; the test passes on a machine without the image.

## Capabilities

No requirement changes: the change declares no delta (`skip_specs`).

## Impact

Code: `test/compose/install_test.go`, `test/compose/project_test.go`, `test/compose/copy_test.go`. Stored: nothing. Dependencies: none.
