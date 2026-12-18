## Purpose

The model is called through the gateway, which holds the engine's key. A vendor's runtime, the program of somebody
else that a subscription engine starts, runs in a container of its own that reaches the gateway and the internet and
nothing else of Duq. The core holds no key and starts no program.

## ADDED Requirements

### Requirement: The core calls the model through the gateway
The core SHALL call the model only by the gRPC service `duq.engine.v1.EngineService` of the gateway at `DUQ_GATEWAY_ADDR`;
if that variable is absent or empty it SHALL write one line `duq: <error>` naming it and exit with code 1. The core
SHALL read no `DUQ_ENGINE*` variable and SHALL start no program. What the owner observes of a turn, its draft
included, SHALL be what the owner observed when the core ran the engine.

#### Scenario: The owner is answered by the model through the gateway
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner sends `Reply with the single word: pong`
- **THEN** the owner sees the draft of the answer and receives a message whose text contains `pong`
- **AND** the journal holds that turn's `model.replied` with its usage

#### Scenario: Pipeline: Core without the gateway's address
- **GIVEN** an environment without `DUQ_GATEWAY_ADDR`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_GATEWAY_ADDR`

#### Scenario: Pipeline: A step through the gateway keeps the engine's contract
- **GIVEN** an engine served over gRPC that reports two messages while it answers and then replies
- **WHEN** a step is called through the client
- **THEN** the caller's watch receives the two messages in order, and the step returns the reply with its usage

#### Scenario: Pipeline: A named failure of the engine keeps its name
- **GIVEN** an engine served over gRPC whose step fails with each of the engine port's named errors in turn
- **WHEN** a step is called through the client
- **THEN** each error is the same named error to `errors.Is` and has the same text

### Requirement: A vendor's runtime runs in its own container
For an engine whose adapter starts a vendor's program, the stack SHALL run the program `duq-engine` as the service
`engine`, with the runtime's executable and the volume `engine-data` mounted there and not into the core. That
service SHALL be on a network with the gateway only. For an engine without a runtime the stack SHALL run no service
`engine`, and the gateway SHALL call the model provider itself.

#### Scenario: The core's container holds no runtime and no engine key
- **GIVEN** the production installation
- **WHEN** `docker compose exec duq env` and `docker inspect` of the core's container are read
- **THEN** the environment holds no variable that starts with `DUQ_ENGINE`, and the container has no mount of the
  runtime and no volume `engine-data`

#### Scenario: The runtime's container reaches only the gateway
- **GIVEN** the production installation with the engine `claude`
- **WHEN** the names `gateway`, `postgres`, `nats` and `duq` are resolved inside the service `engine`
- **THEN** `gateway` resolves and the other three do not

#### Scenario: Pipeline: Without a runtime the stack has no service engine
- **WHEN** the embedded `compose.yaml` is parsed
- **THEN** the service `engine` has the profile `runtime`, the one network `engine`, the runtime's mount and the
  volume `engine-data`; the service `duq` has neither mount; and `duq` depends on `engine` with `required: false`

#### Scenario: Pipeline: The runtime's program refuses an engine without a runtime
- **GIVEN** `DUQ_ENGINE=native`
- **WHEN** `duq-engine` is started
- **THEN** it exits with 1 and standard error is `duq-engine: DUQ_ENGINE: the engine native has no runtime`

### Requirement: A stopped runtime's service fails the turn
A model call while the service `engine` or the gateway is not running SHALL fail at once, and the turn SHALL fail as
a turn whose engine fails. No call SHALL wait for a service to appear.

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
through the gateway's service `duq.engine.v1.CredentialsService`, which SHALL serve no other secret. The table `credentials`
SHALL NOT exist.

#### Scenario: Deployment seals the kept sign-in
- **GIVEN** the production installation whose table `credentials` holds the engine's key or token
- **WHEN** the pipeline deploys this change
- **THEN** the table `credentials` does not exist, the table `secrets` holds the row `engine/<DUQ_ENGINE>`, and the
  owner's next message is answered without a new sign-in

#### Scenario: Pipeline: The kept sign-in is sealed by the migration
- **GIVEN** the rows of `credentials` holding `K` for the engine `native`
- **WHEN** the migration's function turns them into rows of `secrets`
- **THEN** it gives one row named `engine/native` whose sealed value opens to `K`

#### Scenario: Pipeline: The credentials service serves one secret
- **GIVEN** a credentials service of the engine `claude` on a store that also holds `channel/telegram`
- **WHEN** a client saves `T`, loads, removes and loads again
- **THEN** the first load returns `T`, the second reports that nothing is kept, and `channel/telegram` is unchanged

### Requirement: Each kind of engine has its sign-in command
An engine without a runtime SHALL be signed in by `duq-gateway login`, and an engine with a runtime by
`duq-engine login`; each SHALL take the flag `--status`, with the exit statuses 0, 1 and 2 that
`install` states. A sign-in command of the other kind SHALL end with an error that names the right command.

#### Scenario: The engine is switched to a subscription runtime and back
- **GIVEN** the production installation with the engine `native`
- **WHEN** the install command switches the engine to a subscription runtime and its sign-in is completed, the owner
  sends `hello`, the install command switches the engine back to `native`, and the owner sends `hello` again
- **THEN** both messages are answered, the first while the service `engine` runs and the second while no container of
  it exists

#### Scenario: Pipeline: The gateway's sign-in refuses an engine with a runtime
- **GIVEN** `DUQ_ENGINE=claude`
- **WHEN** `duq-gateway login` runs
- **THEN** it exits with 1 and standard error is
  `duq-gateway: DUQ_ENGINE: the engine claude is signed in by duq-engine login`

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
