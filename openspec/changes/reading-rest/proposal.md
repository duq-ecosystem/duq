## Why

The full reading left findings no other change holds: in the contract suites of the ports, in the table of models,
in the version's tests, in the commands of the program `duq`, in the stack's files and in the documents. Each is
small; together they are the last of the reading.

## What Changes

- Every finding of the design's list is fixed where it stands. Nothing the owner observes changes, except that an
  installation started by hand from `.env.example` is consistent. Nothing new is stored. No dependency is added.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the table of models is checked against the registered adapters at the start.

## Impact

Code: the packages `<port>test`, `internal/models`, `internal/version` (tests), `internal/tools`, `cmd/duq`
(`main.go`, `pair.go`, `outside.go` and their tests), `test/integration`, `test/compose/install_test.go`,
`deploy/compose.yaml`, `deploy/.env.example`, `docs/architecture.md`, `docs/capabilities.md`, `go.mod` (a comment).
