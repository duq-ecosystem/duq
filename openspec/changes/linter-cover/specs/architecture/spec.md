## ADDED Requirements

### Requirement: Every package has an import rule

Every Go package of this repository outside `internal/gen` and the tests' packages SHALL be matched by a strict
depguard rule. `internal/gen` and gRPC SHALL be importable only by the adapters of a gRPC service and the
composition roots.

#### Scenario: Pipeline: A package without a rule fails the linter's own check

- **WHEN** the list of packages of `go list ./...` is compared with the files the depguard rules match, by the
  linter run on a file added on purpose to a package the rules do not name
- **THEN** the linter refuses an import of `internal/agent` in that file

#### Scenario: Pipeline: A port may not import the generated code

- **WHEN** a file of `internal/nodes` imports `internal/gen/duq/node/v1`
- **THEN** the linter refuses it
