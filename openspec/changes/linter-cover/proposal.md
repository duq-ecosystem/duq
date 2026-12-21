## Why

`A-3` states import rules that no linter rule holds. Eight packages have no rule at all (`internal/nodes`,
`internal/secrets`, `internal/nodes/link`, `internal/credentials/file`, `internal/engine/registry`,
`internal/migrations`, `internal/version`, `internal/atomicfile`, `internal/environment`), so each may import an
adapter, the generated code or the agent unseen. Nothing confines `internal/gen` and gRPC to the adapters that
speak it, and three rules allow `internal/gen` to packages that do not use it.

## What Changes

- Every package under `internal/` and `cmd/` is covered by a strict depguard rule.
- `internal/nodes` and `internal/secrets` join the rule of the ports.
- `internal/gen` and `google.golang.org/grpc` are allowed only to the packages that use them today.
- The allowances no package uses are removed.
- `A-3` says what the rules hold, no more and no less.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: every package has an import rule.

## Impact

Code: `.golangci.yaml`, `docs/architecture.md`. Stored: nothing. Dependencies: none.
