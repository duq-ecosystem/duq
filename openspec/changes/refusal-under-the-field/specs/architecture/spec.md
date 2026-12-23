## MODIFIED Requirements

### Requirement: The installer is an application with its ports

`internal/install` SHALL import no adapter, no adapter registry, `os/exec` and `net/http`; it SHALL reach the
terminal and Docker Compose through the ports `Screen` and `Stack` it declares. `cmd/duq` SHALL hold no use case of
the installation: a channel's credential, a node's key and the engine's sign-in are the package
`internal/provision`. A question SHALL be asked until its answer is accepted by one mechanism, `Ask` of the port
`Screen`, for the installer and for the engine's sign-in alike; no package SHALL hold a loop of its own over a
question.

#### Scenario: Pipeline: The installer may start no program

- **WHEN** a file of `internal/install` imports `os/exec`, `net/http`, `internal/engine/registry` or
  `internal/channel/registry`
- **THEN** the linter refuses it

#### Scenario: The installer installs as before without an address

- **WHEN** the install command of `README.md` is run on a clean machine with the engine of a vendor's runtime, and
  then `/engine` switches to another engine and back
- **THEN** every question, line and result is as before the change but those of a public address, which are gone,
  and Duq answers the owner after each step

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
- **THEN** it is green with the tests of `internal/node` importing `internal/nodes/link` and the tests of
  `internal/discovery` importing `internal/approval`; the tests of `internal/engine/native` import no
  `internal/provision`, and the tests of `internal/install/screen` no `internal/engine/adapter`
