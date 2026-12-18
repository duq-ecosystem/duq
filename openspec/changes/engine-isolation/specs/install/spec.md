## MODIFIED Requirements

### Requirement: The installer signs the engine in

Before it starts the core the installer SHALL start the database and ask the engine whether it is signed in and, when
it is not, SHALL run the engine's sign-in on its own terminal: `duq login` in the container of the service `engine`
for an engine with a runtime, and in the core's container otherwise. `duq login --status` SHALL exit with 0 when the
runtime is signed in and with 1 when it is not. `COMPOSE_PROFILES` SHALL be `runtime` for an engine with a runtime,
else empty.

#### Scenario: Install signs a signed-out engine in
- **GIVEN** a signed-out runtime
- **WHEN** `duq install` runs
- **THEN** it has run the sign-in in the container that runs the engine, with the database started, before it started the core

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
- **WHEN** `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login status of a signed-out runtime
- **GIVEN** a signed-out runtime
- **WHEN** `duq login --status` runs
- **THEN** it exits with 1 and prints nothing to standard error

#### Scenario: Pipeline: The installer chooses the service and the profile by the engine
- **WHEN** the installer runs for each registered engine adapter in turn
- **THEN** for an adapter with a runtime it has run `login --status` in the service `engine` and written
  `COMPOSE_PROFILES=runtime`, and for an adapter without one it has run it in the service `duq` and written an empty
  `COMPOSE_PROFILES`
