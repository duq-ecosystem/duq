## MODIFIED Requirements

### Requirement: The engine is closed after its steps

The service of a vendor's runtime SHALL close its engine only after every step it serves has returned, and in one
place. It SHALL open its listener before it builds its engine. `SIGTERM` or `SIGINT` SHALL end it with the status
0 whenever it comes, before the service serves included; an error of its server that comes first SHALL end it with
the status 1 and that error.

#### Scenario: Pipeline: A stop waits for the step

- **WHEN** the engine's service is stopped while a step runs
- **THEN** the engine is closed after that step returned

#### Scenario: Pipeline: A service stopped before it serves ends without an error

- **GIVEN** a valid configuration of `duq engine`, a listener in memory, and a context that has ended
- **WHEN** the command `engine` is called through the program's function with that context
- **THEN** it returns without an error, and the listener is closed

#### Scenario: Pipeline: A service whose listener fails ends with its error

- **GIVEN** a valid configuration of `duq engine` and a listener whose `Accept` fails with `broken`
- **WHEN** `duq engine` is called through the program's function
- **THEN** it returns 1, and standard error is one line that holds `broken`

#### Scenario: The service of the runtime stops with the status 0

- **GIVEN** the production installation on an engine with a runtime
- **WHEN** the service is stopped with `docker compose stop engine` and started again with
  `docker compose up -d --wait`
- **THEN** `docker compose ps --all` showed the stopped service as `Exited (0)`, and the owner's next message is
  answered
