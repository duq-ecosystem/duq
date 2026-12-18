## Purpose

The core makes the model call and holds no key. A provider is called through the gateway, which adds the kept key. A
vendor's runtime, the program of somebody else that a subscription engine starts, runs in a container of its own. The
engine's secret is kept in the store of secrets.

## ADDED Requirements

### Requirement: The core calls the provider through the gateway without a key
For an engine without a runtime the core SHALL make each call to the model provider itself, at the gateway's
address and without a key. The gateway SHALL pass the request to the provider's address with the kept key added and
SHALL pass the answer back as it arrives. What the owner observes of a turn, its draft included, SHALL be unchanged.

#### Scenario: The owner is answered by the model through the gateway
- **GIVEN** the production installation with the engine `native`, signed in
- **WHEN** the owner sends `Reply with the single word: pong`
- **THEN** the owner sees the draft of the answer and receives a message whose text contains `pong`
- **AND** the journal holds that turn's `model.replied` with its usage

#### Scenario: Pipeline: A call without a key gets the kept key on its way
- **GIVEN** the gateway's pass-through on a store that holds `K` for the engine `native`, and a provider that records
  what it receives
- **WHEN** the adapter built without credentials makes a step at the pass-through's address
- **THEN** the adapter's request held no `Authorization`, the provider received `Authorization: Bearer K` at the
  path the adapter called, and the step returns the provider's reply with its usage

#### Scenario: Pipeline: The answer passes back as it arrives
- **GIVEN** a provider that writes two events of a streamed answer and then waits
- **WHEN** a request is made through the pass-through
- **THEN** both events are read from the pass-through before the provider ends the answer

#### Scenario: Pipeline: A call without a kept key is a signed-out engine
- **GIVEN** the pass-through on a store without a secret of the engine
- **WHEN** the adapter makes a step
- **THEN** the step fails with the engine port's error of a signed-out engine, and the provider received nothing

### Requirement: The core's container holds no engine key and no runtime
The core SHALL read no key of an engine, SHALL start no program, and its container SHALL have no mount of a runtime
and no volume `engine-data`. The service of the gateway that returns an engine's secret SHALL NOT be reachable from
the core's container.

#### Scenario: The core's container holds no runtime and no engine key
- **GIVEN** the production installation
- **WHEN** `docker compose exec duq env` and `docker inspect` of the core's container are read
- **THEN** the environment holds no key of the provider, and the container has no mount of the runtime and no volume
  `engine-data`

#### Scenario: Pipeline: The core cannot reach the secrets of the gateway
- **WHEN** the embedded `compose.yaml` is parsed
- **THEN** the volume `engine-socket` is mounted into the services `gateway` and `engine` only, and the gateway
  publishes and names no TCP address of its credentials service

### Requirement: A vendor's runtime runs in its own container
For an engine whose adapter starts a vendor's program, the stack SHALL run the program `duq-engine` as the service
`engine`, with the runtime's executable and the volume `engine-data` mounted there, and the core SHALL call the
engine through it. That service SHALL share a network with the core only and SHALL NOT reach Postgres, NATS or the
gateway's ports. For an
engine without a runtime the stack SHALL run no service `engine`.

#### Scenario: The runtime's container does not reach the database or the bus
- **GIVEN** the production installation with the engine `claude`
- **WHEN** the names `duq`, `gateway`, `postgres` and `nats` are resolved inside the service `engine`
- **THEN** the first resolves and the other three do not

#### Scenario: Pipeline: Without a runtime the stack has no service engine
- **WHEN** the embedded `compose.yaml` is parsed
- **THEN** the service `engine` has the profile `runtime`, the one network `runtime`, the runtime's mount and the
  volume `engine-data`; the service `duq` has neither mount; and `duq` depends on `engine` with `required: false`

#### Scenario: Pipeline: The runtime's program refuses an engine without a runtime
- **GIVEN** `DUQ_ENGINE=native`
- **WHEN** `duq-engine` is started
- **THEN** it exits with 1 and standard error is `duq-engine: DUQ_ENGINE: the engine native has no runtime`

#### Scenario: Pipeline: A step through the service keeps the engine's contract
- **GIVEN** an engine served over gRPC that reports two messages while it answers and then replies
- **WHEN** a step is called through the client
- **THEN** the caller's watch receives the two messages in order, and the step returns the reply with its usage

#### Scenario: Pipeline: A named failure of the engine keeps its name
- **GIVEN** an engine served over gRPC whose step fails with each of the engine port's named errors in turn
- **WHEN** a step is called through the client
- **THEN** each error is the same named error to `errors.Is` and has the same text

### Requirement: A stopped service fails the turn at once
A model call while the service `engine`, or for an engine without a runtime the gateway, is not running SHALL fail
at once, and the turn SHALL fail as a turn whose engine fails. No call SHALL wait for a service to appear.

#### Scenario: A stopped runtime's service fails the turn
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose stop engine` is run and the owner sends `hello`
- **THEN** the owner receives an answer that starts with `Turn failed: `
- **AND** after `docker compose start engine` the owner's next message is answered

#### Scenario: Pipeline: A step to a service that is down fails at once
- **GIVEN** a client of the engine service whose connection has no server
- **WHEN** a step is called without a deadline
- **THEN** it returns an error

### Requirement: The engine's secret is kept in the store
A key or a token that the sign-in of an engine hands to Duq SHALL be kept in the store of secrets under
`engine/<adapter name>` and nowhere else. The program `duq-engine` SHALL read, replace and remove that one secret
through the gateway's credentials service, which SHALL serve no other secret. The table `credentials` SHALL NOT
exist.

#### Scenario: A clean installation keeps the engine's key in the store
- **GIVEN** the production server without an installation
- **WHEN** the owner runs the install command with the engine `native` and enters the provider's key
- **THEN** the table `secrets` holds the row `engine/native`, the database has no table `credentials`, and the
  owner's first message is answered

#### Scenario: Pipeline: The migrations leave no table of credentials
- **GIVEN** the empty database of the integration tests
- **WHEN** the migrations are applied
- **THEN** the database has the table `secrets` and no table `credentials`

#### Scenario: Pipeline: The credentials service serves one secret
- **GIVEN** a credentials service of the engine `claude` on a store that also holds `channel/telegram`
- **WHEN** a client saves `T`, loads, removes and loads again
- **THEN** the first load returns `T`, the second reports that nothing is kept, and `channel/telegram` is unchanged

### Requirement: Every engine is signed in by one command
`duq-engine login` SHALL sign in the engine named by `DUQ_ENGINE`, with or without a runtime, and SHALL take the
flag `--status`, with the exit statuses 0, 1 and 2 that `install` states. No other program SHALL have a sign-in
command of an engine.

#### Scenario: The engine is switched to a subscription runtime and back
- **GIVEN** the production installation with the engine `native`
- **WHEN** the install command switches the engine to a subscription runtime and its sign-in is completed, the owner
  sends `hello`, the install command switches the engine back to `native`, and the owner sends `hello` again
- **THEN** both messages are answered, the first while the service `engine` runs and the second while no container of
  it exists

#### Scenario: Pipeline: The sign-in serves an engine without a runtime
- **GIVEN** `DUQ_ENGINE=native` and no `DUQ_ENGINE_URL`
- **WHEN** `duq-engine login --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq-engine: ` and contains
  `DUQ_ENGINE_URL`

#### Scenario: Pipeline: The core has no sign-in command
- **WHEN** `duq login` is run
- **THEN** it exits with 1 and standard error is `duq: unknown command: login`

### Requirement: The Antigravity runtime is given a clean environment
The Antigravity adapter SHALL start its runtime with exactly the variables `HOME`,
`AGY_CLI_FORCE_FILE_TOKEN_STORAGE` and `AGY_CLI_AUTO_COMPACT_OVERRIDE`, and with none of its own process.

#### Scenario: The Antigravity runtime is given a clean environment
- **GIVEN** the production installation with the engine `antigravity`, signed in
- **WHEN** the owner sends `hello`
- **THEN** the owner is answered

#### Scenario: Pipeline: The runtime's command holds three variables
- **GIVEN** a process whose environment holds `DUQ_POSTGRES_DSN`
- **WHEN** the Antigravity adapter builds the command of its runtime
- **THEN** the command's environment holds exactly the three variables
