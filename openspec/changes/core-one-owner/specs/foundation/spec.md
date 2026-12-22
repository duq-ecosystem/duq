## ADDED Requirements

### Requirement: The core checks before it opens

The core SHALL refuse what it can refuse without its store — a variable, the engine's configuration, the default
channel's name, the clients of the MCP servers and of the Registry, the discovery — before it opens its database.
With the database open it SHALL build the default channel and ask the platform to accept its credential before it
opens anything else. A core that refuses its start SHALL exit with 1 and one line, its database closed and no
listener opened.

#### Scenario: Pipeline: A core without a transport of the connectors opens no database
- **GIVEN** a complete environment, an outside without a transport of the connectors, and a database that fails the
  test when it is opened
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that starts with `duq: ` and holds `has no transport`, and the
  database was not opened

#### Scenario: Pipeline: A credential the platform refuses stops the core before it listens
- **GIVEN** a complete environment, a database in memory with a kept credential, a channel whose check refuses the
  credential with `refused`, and a listener that fails the test when it is opened
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that holds `refused`, and the database was closed once

#### Scenario: Pipeline: A core whose agent cannot be built leaves nothing open
- **GIVEN** a complete environment, a database in memory with a kept credential, a default channel that does not
  show approval cards, and a listener that fails the test when it is opened
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is one line that names the channel, the database was closed once, and no
  goroutine the core started is left

### Requirement: What the core runs has one owner

One function of `cmd/duq` SHALL open what the core runs — the engine, one context, and in it the sign-ins, the HTTP
server, the link of the nodes, the listeners and the agent — and SHALL close it in one place that every return
after the opening passes. Nothing else SHALL close a part of the core but the function that opens and closes the
database. A failure of the second listener SHALL close the first and name `DUQ_NODES_ADDR`.

#### Scenario: Pipeline: A node listener that cannot be opened closes the HTTP listener
- **GIVEN** a core whose outside opens the listener of `DUQ_HTTP_ADDR` and refuses the one of `DUQ_NODES_ADDR` with
  `in use`
- **WHEN** the core's function is called
- **THEN** it returns 1, standard error is `duq: DUQ_NODES_ADDR: in use`, and the listener of `DUQ_HTTP_ADDR` was
  closed

#### Scenario: Pipeline: A stop answers the request under way and ends the core
- **GIVEN** a core that serves on listeners in memory, and a request of `GET /health` under way whose database
  answers only when the request's context has ended
- **WHEN** the context of the core's function is ended
- **THEN** the request is answered with the status 503, the core's function returns without an error, both
  listeners are closed, the database was closed once, and no goroutine the core started is left

#### Scenario: A core stopped and started again serves the owner as before
- **GIVEN** the production installation deployed with this change
- **WHEN** the core is stopped with `docker compose stop core` and started again with `docker compose up -d --wait`
- **THEN** `docker compose ps --all` showed the stopped core as `Exited (0)`, `GET /health` of the started core
  answers 200, and the owner's next message is answered

### Requirement: The first thing that ends the run ends the core

Whatever ends the run SHALL end its one context with itself as the cause: the signal, a refusal of the start, the
end of a server or of the agent, a notice the agent did not take. The first cause SHALL be the outcome: the status
1 and one line that holds it, and the status 0 for the signal. A part that failed SHALL end every other part, a
request under way included; an error of the closing SHALL be joined.

#### Scenario: Pipeline: A part that fails ends a request under way
- **GIVEN** a core that serves on listeners in memory, a request of `GET /health` under way whose database answers
  only when the request's context has ended, and a listener of the nodes that then fails with `broken`
- **WHEN** the listener of the nodes fails
- **THEN** the core's function returns 1, standard error is one line that holds `broken`, and the request was
  answered

#### Scenario: Pipeline: A stop while the agent starts is no error
- **GIVEN** a core whose journal ends the context of the core's function when it is first read, and returns that
  context's error
- **WHEN** the core's function is called
- **THEN** it returns without an error

## MODIFIED Requirements

### Requirement: Processes stop on a termination signal
On `SIGTERM` or `SIGINT` the core SHALL end everything it runs — the HTTP server and its requests in progress, the
link of the nodes and its streams, the agent, the sign-ins to the connectors' servers under way — then close its
engine and its database connections, and exit with code 0. On the same signals the node SHALL close its connection
to the core and exit with code 0.

#### Scenario: Core stops on SIGTERM
- **GIVEN** a running core that has written the `listening` line
- **WHEN** it receives `SIGTERM`
- **THEN** it exits with code 0

#### Scenario: Node stops on SIGTERM
- **GIVEN** a running node that has written the `ready` line
- **WHEN** it receives `SIGTERM`
- **THEN** it exits with code 0
