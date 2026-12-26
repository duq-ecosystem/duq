## MODIFIED Requirements

### Requirement: The node has an application package

What the node does for the core SHALL be the exported package `pkg/node`, which imports no program of the machine and
no file. What the application asks of the machine SHALL be implemented in `internal/node/host` and `pkg/node/local`.
`cmd/duq-node` SHALL hold the configuration, the connection and the wiring, and no adapter.

#### Scenario: Pipeline: The node's application reaches nothing of the machine

- **WHEN** the linter runs
- **THEN** it refuses `os`, `os/exec`, `net`, `net/http` and `syscall` in `pkg/node`, and `os/exec` and `net` in
  `cmd/duq-node`

### Requirement: A package only some import is imported only by them, in tests too

For every package `AGENTS.md` says only named packages import, the linter SHALL hold one rule `only-<package>` that
refuses its import in every file, tests included, outside its own directory, the directories of those packages and
`test/`, whose two packages MAY import anything. A test that reaches across by a scenario's demand SHALL be named in
the row and in the rule. The rule `application-tests` SHALL NOT exist.

#### Scenario: Pipeline: A test that imports a package of the composition root alone fails the linter
- **WHEN** the linter checks a test file of `internal/api` that imports `internal/provision`, one of
  `internal/agent` that imports `internal/nodes/link`, and one of `internal/pairing` that imports
  `internal/secrets/postgres`
- **THEN** it fails for each, naming the package and who imports it

#### Scenario: Pipeline: The tests named in a row still import what the row names
- **WHEN** the linter runs over the repository
- **THEN** it is green with the tests of `pkg/node` importing `internal/nodes/link` and the tests of
  `internal/discovery` importing `internal/approval`; the tests of `internal/engine/native` import no
  `internal/provision`, and the tests of `internal/install/screen` no `internal/engine/adapter`
