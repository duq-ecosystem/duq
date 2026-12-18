## ADDED Requirements

### Requirement: An engine that cannot be reached is named
When the core cannot reach the engine, the turn SHALL fail with the engine port's error `the engine is not reachable.`,
and the owner SHALL receive `Turn failed: the engine is not reachable.` and no text of the transport.

#### Scenario: A stopped runtime's service is named
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose stop engine` is run and the owner sends `hello`
- **THEN** the owner receives `Turn failed: the engine is not reachable.`
- **AND** after `docker compose start engine` the owner's next message is answered

#### Scenario: Pipeline: Unavailable is the unreachable engine
- **GIVEN** the client of the engine over gRPC joined to a server that is not serving
- **WHEN** a step is made
- **THEN** it fails with the error `the engine is not reachable.`, which is the engine port's named error
