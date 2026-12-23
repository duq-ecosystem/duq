## REMOVED Requirements

### Requirement: An engine that cannot be reached is named
**Reason**: The stop of the engine's service is no failure of a turn: the turn waits for the service, as it waits
for a stopped core.
**Migration**: None. A journal keeps the failed turns it holds; `A turn waits for the engine's service` states what
a turn does from now on.

## ADDED Requirements

### Requirement: A turn waits for the engine's service
The stop of the service that runs the engine's runtime SHALL NOT fail a turn. A step cut by that stop SHALL leave
nothing in the journal, and its turn SHALL be taken again from the journal, with no engine session named. A step
made while the service does not serve SHALL wait until it serves. The owner SHALL receive the answer once and no
message that the turn failed. A failure the service reports of its runtime SHALL fail the turn as before.

#### Scenario: A deployment during a turn does not fail it
- **GIVEN** the production installation with an engine that has a runtime, and the owner's message the engine is
  working on
- **WHEN** `docker compose restart engine` is run
- **THEN** the owner receives the answer to that message, once, and no `Turn failed`
- **AND** the journal holds one `turn.started` and one `turn.finished` without an error for that turn

#### Scenario: A message sent while the runtime's service is stopped is answered when it starts
- **GIVEN** the production installation with an engine that has a runtime
- **WHEN** `docker compose stop engine` is run, the owner sends `hello`, and `docker compose start engine` is run
- **THEN** the owner receives nothing while the service is stopped, and the answer to `hello` after it starts

#### Scenario: Pipeline: A step cut by the stop of the engine's service is taken again
- **GIVEN** an agent whose engine answers `first` in the session `kept` and ends the first step of `second` with
  `engine.ErrUnreachable`
- **WHEN** the owner sends `first` and then `second`
- **THEN** the engine is called three times, the third time with an empty session and the messages of both turns
- **AND** the owner is sent the two answers and nothing else, and the journal holds one `turn.started` for each
  message and no `turn.finished` with an error

#### Scenario: Pipeline: A step waits until the engine's service serves
- **GIVEN** the client of the engine over gRPC whose first connection is refused, and a served engine behind the
  next one
- **WHEN** a step is made
- **THEN** it returns the reply of the served engine

#### Scenario: Pipeline: The stop of the engine's service during a step cuts the step
- **GIVEN** the client of the engine over gRPC, and a served engine working on its step
- **WHEN** the server is stopped
- **THEN** the step fails with `engine.ErrUnreachable`
