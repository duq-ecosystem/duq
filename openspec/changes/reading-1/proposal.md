## Why

The owner ordered every line of the repository read and what is bad rewritten or cut. Part 1 of that reading is
`cmd/duq`, the pipeline's files, the linter configuration and the documents at the root. It found configuration the
core demands and never uses, a half-built `server` that breaks a dependency cycle by assignment, an error blamed on
a variable by its type, functions that return what their callers throw away, tests that prove nothing, a dead
branch of the pipeline that skips a check, one fact written two and three times in the workflows, and documents
that retell the code.

## What Changes

- Every finding of the design's list is fixed where it stands; nothing the owner observes changes, except that a
  core on an engine without a runtime no longer demands `DUQ_ENGINE_COMMAND` and `DUQ_ENGINE_DIR`.
- Tests that prove nothing are deleted; tests whose name does not say what they show are renamed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the composition root of the core is built whole and demands only what it uses.

## Impact

Code: `cmd/duq`, `.github/workflows`, `.github/actions/environment` (new), `build/ci/Dockerfile`, `.golangci.yaml`,
`AGENTS.md`, `README.md`. Stored: nothing. Dependencies: none.
