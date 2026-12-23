## Why

`writeJSON` of `internal/api` takes its body as `any`, and its comment promises "a struct of strings and booleans",
the reason its encoding cannot fail and its error is not read. Nothing holds the promise: a body that does not
encode would compile, and be answered as a status with half a body. The function is called with three types only,
`healthBody`, `nodeInfo` and `errorBody`.

## What Changes

- `writeJSON` takes one of the three bodies the adapter answers with, by a type constraint; a call with another type
  does not compile.

Nothing a caller of the HTTP adapter observes changes. No requirement is added, changed or removed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes.

## Impact

- Code: `internal/api/api.go`, the signature of `writeJSON` and its comment.
- Nothing is stored. No dependency, process, table or mechanism is added.
