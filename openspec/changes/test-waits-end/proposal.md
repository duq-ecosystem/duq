## Why

`TestACopyInterruptedWhileItsContainerIsCreatedLeavesNoContainer` (`test/compose/copy_test.go`) waits, after the
copy has returned, for the identifier of the container the test's proxy saw created: `id := <-created`. When the
copy fails before `docker create` reaches the proxy, or the daemon answers the create with an error, nothing is ever
sent, and the test waits until the pipeline's time limit kills the job with no line that names it. A run of the
pipeline hung so in the tests of `test/compose` for ten minutes.

## What Changes

- After the copy has returned, the test takes the identifier if it was sent and fails at once, with the copy's
  error, if it was not.
- A create the daemon answers without a container fails the test with the status, in place of a decode of nothing.

## Capabilities

No requirement changes: the change declares no delta (`skip_specs`). The scenario
`Pipeline: A copy of a program interrupted while its container is created leaves no container` is unchanged.

## Impact

Code: `test/compose/copy_test.go` only. Stored: nothing. Dependencies: none.

Deliberately absent: no time limit of the wait; the copy is synchronous, so what the test waits for has happened or
will not.
