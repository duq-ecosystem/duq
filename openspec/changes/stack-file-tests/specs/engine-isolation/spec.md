## ADDED Requirements

### Requirement: A vendor's runtime runs in its own container, verified on the stack
For an engine whose adapter starts a vendor's program, the stack SHALL run `duq engine` as the service `engine`,
with the runtime's executable and the volume `engine-data` mounted there, and the core SHALL call the engine through
it. The core SHALL start no program, and its container SHALL have no mount of a runtime and no volume `engine-data`.
For an engine without a runtime the stack SHALL run no service `engine`.

#### Scenario: The core's container holds no runtime
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker inspect` of the core's container is read and `docker compose top duq` is run during a turn
- **THEN** the container has no mount of the runtime and no volume `engine-data`, and it runs the one process `duq`

#### Scenario: The engine is switched to a subscription runtime and back
- **GIVEN** the production installation with the engine `native`
- **WHEN** the install command switches the engine to a subscription runtime and its sign-in is completed, the owner
  sends `hello`, the install command switches the engine back to `native`, and the owner sends `hello` again
- **THEN** both messages are answered, the first while the service `engine` runs and the second while no container of
  it exists

#### Scenario: Pipeline: The runtime's command refuses an engine without a runtime
- **GIVEN** `DUQ_ENGINE=native`
- **WHEN** `duq engine` is started
- **THEN** it exits with 1 and standard error is `duq: DUQ_ENGINE: the engine native has no runtime`

### Requirement: The runtime's container holds nothing of Duq, verified on the stack
The service `engine` SHALL be given no address or password of the database, no address of the bus, no
`DUQ_STORE_KEY` and no key of a channel, a provider or a node, and SHALL be on a network of its own with the core,
with no route to Postgres or NATS.

#### Scenario: The runtime's container holds nothing of Duq
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose exec engine env` is read, and the names `duq`, `postgres` and `nats` are resolved inside
  the service `engine`
- **THEN** the environment holds only the variables `DUQ_ENGINE*` of Duq, and the first name resolves and the other
  two do not

## REMOVED Requirements

### Requirement: A vendor's runtime runs in its own container

**Reason**: its scenario read the text of a file of the stack in a test; the owner wants no test of the deployment files.

**Migration**: the requirement `A vendor's runtime runs in its own container, verified on the stack` keeps every other scenario.

### Requirement: The runtime's container holds nothing of Duq

**Reason**: its scenario read the text of a file of the stack in a test; the owner wants no test of the deployment files.

**Migration**: the requirement `The runtime's container holds nothing of Duq, verified on the stack` keeps every other scenario.
