## MODIFIED Requirements

### Requirement: The installer signs the engine in
Before it starts the stack the installer SHALL ask the engine whether it is signed in and, when it is not, SHALL run
its sign-in on its own terminal: `duq-gateway login` in the gateway's container for an engine without a runtime,
`duq-engine login` in the container of the service `engine` for one with it. With `--status` either SHALL exit with 0
when signed in and with 1 when not. `COMPOSE_PROFILES` SHALL be `runtime` for an engine with a runtime, else empty.

#### Scenario: Install signs a signed-out engine in
- **GIVEN** a signed-out runtime
- **WHEN** `duq install` runs
- **THEN** it has run the sign-in in the container of the engine's kind, with the database started, before it started
  the stack

#### Scenario: Signed-in engine is not signed in again
- **GIVEN** a signed-in runtime
- **WHEN** `duq install` runs
- **THEN** it has not run the sign-in

#### Scenario: Failed sign-in fails the install
- **GIVEN** a sign-in that exits with a non-zero status
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status and has not started the stack

#### Scenario: Login status of a signed-in runtime
- **GIVEN** a signed-in runtime
- **WHEN** the engine's sign-in command runs with `--status`
- **THEN** it exits with 0

#### Scenario: Login status of a signed-out runtime
- **GIVEN** a signed-out runtime
- **WHEN** the engine's sign-in command runs with `--status`
- **THEN** it exits with 1 and prints nothing to standard error

#### Scenario: Pipeline: The installer chooses the container and the profile by the engine
- **WHEN** the installer runs for each registered engine adapter in turn
- **THEN** for an adapter with a runtime it has run `engine login --status` and written `COMPOSE_PROFILES=runtime`,
  and for an adapter without one it has run `gateway login --status` and written an empty `COMPOSE_PROFILES`

### Requirement: Login status tells an error from a signed-out runtime

The engine's sign-in command with `--status` SHALL exit with 2 and one line `<program>: <error>` on standard error
when it cannot tell whether the engine is signed in. The installer SHALL run the sign-in only when the status is 1;
any other non-zero status SHALL end the installer with a non-zero status, after the output of the status command.

#### Scenario: Login status reports an error
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** `duq-gateway login --status` runs
- **THEN** it exits with 2 and standard error is `duq-gateway: DUQ_ENGINE: no engine adapter named "nothing"`

#### Scenario: Failed login status fails the install
- **GIVEN** a status command of the sign-in that exits with 2
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status after the line `<program>: <error>` of the status, and has neither run the
  sign-in nor started the stack

### Requirement: An interrupt ends the installer at a question
`duq install`, `duq-gateway login` and `duq-engine login` SHALL end with the exit status 130 and the single line `<program>: interrupted` on standard
error when they fail after `SIGINT` or `SIGTERM` arrived, whatever the step they were at returned, and `duq install`
SHALL end so when Ctrl-C is pressed in a question or a step of its styled dialogue; the installer SHALL end so while it
waits for an answer.

#### Scenario: Ctrl-C at a question ends the installer
- **GIVEN** the install command waiting at the engine menu
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted`, ends with the exit status 130, and the shell prompt returns

#### Scenario: Pipeline: SIGINT at the first question ends the installer
- **GIVEN** `duq install` waiting at its first question, `Channel [1-<n>]: `, for an input nobody writes to
- **WHEN** it receives `SIGINT`
- **THEN** it exits with 130 and standard error is `duq: interrupted`

