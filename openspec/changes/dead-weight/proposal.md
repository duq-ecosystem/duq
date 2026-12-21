## Why

The owner ordered every line of the repository read. The reading found tests that show nothing (a constant compared
with its copy, a file's text compared with phrases typed from it, a test of a test double, of a library or of
Compose and Postgres themselves, an exact duplicate of another test), tests of the deployment files the owner
forbade, and code nothing calls. They are a third of the weight of the test suite's noise and hide what the real
tests show.

## What Changes

- Every test of the design's list is deleted, with the helpers only it used.
- Code nothing calls is deleted.
- No behaviour the owner observes changes. Nothing is stored. No dependency is added.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: a test shows a behaviour of this repository's code.
- `secrets`, `channel-choice`, `version-greeting`, `foundation`, `install`: the scenarios that demanded a test which
  shows nothing are gone; a real fact among them is verified by the code that fails fast or on the production
  installation.

## Impact

Tests across the repository, `test/compose/compose_test.go` (deleted), `internal/memory`, `internal/tasks`
(deleted), `internal/engine` (`Errors`), `internal/engine/process` (`Exited`), `proto/buf.yaml`,
`docs/capabilities.md`, `AGENTS.md`.
