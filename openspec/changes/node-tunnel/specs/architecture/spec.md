## ADDED Requirements

### Requirement: The node has an application package

What the node does for the core SHALL be the package `internal/node`, which imports no program of the machine and
no file. `cmd/duq-node` SHALL hold configuration, the connection and the implementations of what the application
asks of the machine.

#### Scenario: Pipeline: The node's application reaches nothing of the machine

- **WHEN** the linter runs
- **THEN** it refuses `os`, `os/exec`, `net` and `syscall` in `internal/node`
