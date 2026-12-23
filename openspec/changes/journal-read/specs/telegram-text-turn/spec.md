## MODIFIED Requirements

### Requirement: The package internal/agent imports ports only
`internal/agent` SHALL import the standard library (except `net`, `net/http`, `os`, `os/exec`, `database/sql`,
`syscall`), `internal/dialog`, `internal/approval`, `internal/said`, `internal/toolschema`, the port packages
(`internal/engine`, `internal/channel`, `internal/command`, `internal/identity`, `internal/journal`, `internal/tools`),
and `golang.org/x/sync/errgroup` only. Only `cmd/duq` SHALL import `internal/agent`.

#### Scenario: Pipeline: The import rules of the application hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports any other package of this module, or one
  of the six refused packages of the standard library, fails it
