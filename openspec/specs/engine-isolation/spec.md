# engine-isolation Specification

## Purpose

A vendor's runtime, the program of somebody else that a subscription engine starts, runs in a container of its own:
apart from Duq's database, bus and keys, with its own sign-in. The core reaches it through the engine port.

## Requirements

### Requirement: The core calls the runtime through the engine port
A model call of an engine with a runtime SHALL be served by the service `engine` with the engine port's contract
unchanged: what the model writes while it answers is reported in order, the reply carries its usage, a named error
of the port keeps its name and its text, and a cancelled call is cancelled in the runtime.

#### Scenario: Pipeline: A step through the service keeps the engine's contract
- **GIVEN** an engine served over gRPC that reports two messages while it answers and then replies
- **WHEN** a step is called through the client
- **THEN** the caller's watch receives the two messages in order, and the step returns the reply with its usage

#### Scenario: Pipeline: A named failure of the engine keeps its name
- **GIVEN** an engine served over gRPC whose step fails with each of the engine port's named errors in turn
- **WHEN** a step is called through the client
- **THEN** each error is the same named error to `errors.Is` and has the same text

#### Scenario: Pipeline: A cancelled step is cancelled in the served engine
- **GIVEN** an engine served over gRPC whose step waits for its context
- **WHEN** the caller cancels the step
- **THEN** the served engine's context is cancelled and the caller's step returns the cancellation

### Requirement: A stopped service fails the turn at once
A model call while the service `engine` is not running SHALL fail at once, and the turn SHALL fail as a turn whose
engine fails. No call SHALL wait for the service to appear.

#### Scenario: A stopped runtime's service fails the turn
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose stop engine` is run and the owner sends `hello`
- **THEN** the owner receives an answer that starts with `Turn failed: `
- **AND** after `docker compose start engine` the owner's next message is answered

#### Scenario: Pipeline: A step to a service that is down fails at once
- **GIVEN** a client of the engine service whose connection has no server
- **WHEN** a step is called without a deadline
- **THEN** it returns an error

### Requirement: The runtime's sign-in is kept with the runtime
What the sign-in of an engine with a runtime hands to Duq SHALL be kept in the file `credential` of the engine's
directory, readable by its owner only, and not in the database. `duq login` for such an engine SHALL read neither
`DUQ_POSTGRES_DSN` nor `DUQ_STORE_KEY`.

#### Scenario: Pipeline: The kept token is a file only its owner reads
- **GIVEN** an empty engine directory
- **WHEN** a token `T` is saved, loaded, removed and loaded again
- **THEN** after the save the file `credential` has the mode 0600, the first load returns `T`, and the second reports
  that nothing is kept

#### Scenario: Pipeline: The sign-in of a runtime needs no database
- **GIVEN** `DUQ_ENGINE=claude` with its runtime's variables, and neither `DUQ_POSTGRES_DSN` nor `DUQ_STORE_KEY`
- **WHEN** `duq login --status` runs with an empty engine directory
- **THEN** it exits with 1 and prints nothing to standard error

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

### Requirement: A failure of a step stays in its step

The first error of a step's tools SHALL be kept with the step and taken with its parts. An error of a tool that ends
after its step ended SHALL be logged and SHALL NOT fail a later step. An adapter SHALL name the exit of its runtime
only for an error of its connection.

#### Scenario: Pipeline: A late error of a tool does not fail the next step

- **WHEN** a tool of one step returns an error after the next step started
- **THEN** the next step takes no error

#### Scenario: Pipeline: A step's tools are called with the arguments journaled

- **WHEN** the model calls a tool with blank arguments on the native engine
- **THEN** the provider is called with the empty object the step's tool part holds

### Requirement: A runtime's standard error has no bound of a line

A line of a runtime's standard error of any length SHALL be read and logged, and SHALL NOT close the reading.

#### Scenario: Pipeline: A long line of standard error is read whole

- **WHEN** a runtime writes a line longer than 64 KiB to its standard error and then another line
- **THEN** both lines are logged

#### Scenario: A tool answers after its approval on a vendor's runtime

- **WHEN** the owner asks for a tool of a connected server on the engine of a vendor's CLI and approves its card
- **THEN** Duq answers with the tool's result

### Requirement: The engine is closed after its steps

The service of a vendor's runtime SHALL close its engine only after every step it serves has returned.

#### Scenario: Pipeline: A stop waits for the step

- **WHEN** the engine's service is stopped while a step runs
- **THEN** the engine is closed after that step returned

### Requirement: No text is decided once

A reply whose answer has no text but white space SHALL fail its turn with `the engine returned no text.`, decided by
the application for every engine.

#### Scenario: Pipeline: An answer of white space fails the turn

- **WHEN** an engine's reply to a step without tool parts has the text of a line break and spaces
- **THEN** the turn fails with `the engine returned no text.`, and nothing is sent as an answer

#### Scenario: The owner is answered on the runtime's service

- **WHEN** the new version is deployed and the owner sends a message
- **THEN** Duq answers
