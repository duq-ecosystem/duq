## ADDED Requirements

### Requirement: The installer is an application with ports

`internal/install` SHALL import no adapter, no adapter registry, `os/exec` and `net/http`; it SHALL reach the
terminal and Docker Compose through the ports `Screen` and `Stack` it declares. `cmd/duq` SHALL hold no use case of
the installation: a channel's credential, a node's key and the sign-in loop are the package `internal/provision`.

#### Scenario: Pipeline: The installer may not start a program

- **WHEN** a file of `internal/install` imports `os/exec`, `net/http`, `internal/engine/registry` or
  `internal/channel/registry`
- **THEN** the linter refuses it

#### Scenario: Pipeline: The answers of the public address do not depend on their order

- **WHEN** the installer is asked for `DUQ_PUBLIC_EDGE` before `DUQ_PUBLIC_URL`, and in another run after it, with
  the same answers typed
- **THEN** both runs write the same two values, and each question is printed once

#### Scenario: The installer installs as before

- **WHEN** the install command of `README.md` is run on a clean machine with the engine of a vendor's runtime, and
  then `/engine` switches to another engine and back
- **THEN** every question, line and result is as before the change, and Duq answers the owner after each step
