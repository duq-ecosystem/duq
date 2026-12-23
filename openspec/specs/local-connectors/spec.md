# local-connectors Specification

## Purpose

An MCP server published as an npm or PyPI package, without an address, is connected and used like any other, and runs
in a container that holds nothing of Duq.

## Requirements

### Requirement: A server published as a package is found and connected like any other

`connectors_search` SHALL offer an active server of the registry that has no address Duq connects to and has a
package of the type `pypi` or `npm` that speaks `stdio` and whose every required argument has a value, and name the
package in its line. `connectors_connect` SHALL connect it by its name, after the owner's `Approve`; its tools are
offered, asked for and removed as those of any server.

#### Scenario: Duq connects a server published as an npm package
- **GIVEN** the production installation and a server of the registry published as an npm package that needs no key
- **WHEN** the owner asks Duq in Telegram to connect it and approves the card
- **THEN** Duq's message says that the server is connected, and `/connectors` shows it with `npm`, its identifier, its
  version and its tools

#### Scenario: Duq connects a server published as a PyPI package
- **GIVEN** the production installation and a server of the registry published as a PyPI package that needs no key
- **WHEN** the owner asks Duq to connect it and approves the card
- **THEN** Duq's message says that the server is connected, and `/connectors` shows it with `pypi` and its tools

#### Scenario: A tool of a package server answers
- **GIVEN** a package server connected on production
- **WHEN** the owner asks Duq for something its tool answers and approves the card
- **THEN** the journal holds the call of its tool and the result, and Duq's answer is made of it

#### Scenario: Pipeline: The search names the package
- **GIVEN** a registry entry `io.example/notes` without a remote, with the npm package `@example/notes` `1.2.0`,
  `stdio`, and a required variable `NOTES_KEY` without a value
- **WHEN** `connectors_search` is called with the query `notes`
- **THEN** its line ends with `(runs beside Duq: npm @example/notes 1.2.0) (needs a key) (not checked by Duq)`

#### Scenario: Pipeline: The card of a package server names what will run
- **GIVEN** that entry, titled `Notes`
- **WHEN** the model calls `connectors_connect` with `io.example/notes`
- **THEN** the card is `Connect Notes — runs beside Duq: npm @example/notes 1.2.0`, `Asks for: NOTES_KEY` and
  `not checked by Duq`
- **AND** when the registry answers another version after the card, the approved call connects `1.2.0`

#### Scenario: Pipeline: The first package Duq can run is chosen
- **GIVEN** an entry with the packages `mcpb`, `npm` and `pypi`, in that order, all `stdio`
- **WHEN** it is connected
- **THEN** the kept connector's package is the `pypi` one

#### Scenario: Pipeline: A package Duq cannot run is not offered
- **GIVEN** entries without a remote whose only package is `mcpb` or `oci`, speaks `streamable-http`, or has a
  required argument without a value
- **WHEN** `connectors_search` is called with a query that matches each of them
- **THEN** none of them has a line

#### Scenario: Pipeline: A server with an address is connected by its address
- **GIVEN** an entry with a `streamable-http` remote and an npm package
- **WHEN** it is connected
- **THEN** the kept connector has the address and no package

#### Scenario: Pipeline: A new version of a kept package is the same server
- **GIVEN** the connected connector of the npm package `@example/notes` `1.2.0`, and a registry that now answers
  `1.3.0`
- **WHEN** `io.example/notes` is connected again
- **THEN** the text is `Notes is already connected.`, and one connector is kept, with `1.2.0`

### Requirement: A package runs in a container that holds nothing of Duq

The stack SHALL run `duq packages` as the service `packages`: the image of the core, with `npx` and `uvx`, on the one
network `packages`, which it shares with the core alone, with no route to Postgres. Of Duq's variables it SHALL be
given only `DUQ_PACKAGES_DIR` and `DUQ_PACKAGES_GRPC_ADDR`. The core SHALL start no program: it SHALL ask this service
to run a package, over gRPC.

#### Scenario: A package reaches neither the database nor a key of Duq
- **GIVEN** the production installation with a package server connected and called
- **WHEN** the environment of every process of the service `packages` is read there, and the name `postgres` is
  resolved there
- **THEN** no process holds a variable of Duq but the two, and the name does not resolve

### Requirement: The service runs a package as one process

The service SHALL run an npm package by `npx --yes <identifier>@<version>` and a PyPI package by
`uvx --from <identifier>==<version> <identifier>`, each with the package's arguments, in the directory
`DUQ_PACKAGES_DIR`, and SHALL carry its standard input and output to the core. The process SHALL be given `PATH`,
`HOME`, which is that directory, `npm_config_update_notifier=false` and the variables of the package, and nothing else.

#### Scenario: Pipeline: The command of each package type
- **GIVEN** the packages npm `@example/notes` `1.2.0` with the argument `serve`, and PyPI `notes-mcp` `0.3.1` with the
  arguments `--mode` and `fast`, each with the variable `NOTES_KEY=k`
- **WHEN** the service is asked to run them
- **THEN** it starts `npx --yes @example/notes@1.2.0 serve` and `uvx --from notes-mcp==0.3.1 notes-mcp --mode fast`,
  each with exactly `PATH`, `HOME`, `npm_config_update_notifier` and `NOTES_KEY`

#### Scenario: Pipeline: A package of another type is not run
- **WHEN** the service is asked to run a package of the type `oci`
- **THEN** it starts nothing and answers that it runs no package of the type `oci`

#### Scenario: Pipeline: The image runs both kinds of package
- **GIVEN** the service `packages` of `deploy/compose.yaml` on the real Docker Compose
- **WHEN** `npx --version` and `uvx --version` are run in it as its user
- **THEN** each answers its version

### Requirement: A package server lives as long as its session

Duq SHALL keep one process for a connected package server: started when its tools are first needed, within
`DUQ_PACKAGES_START_TIMEOUT`, serving every later request, and started again at the next need after it ended. The end
of the session, by the removal of the connector or the stop of the core, SHALL end the process with every process it
started. A server whose process ended SHALL be told with
`the package ended: <the last 2000 characters of its error output>` as the cause.

#### Scenario: A package server answers after a restart
- **GIVEN** a package server connected on production
- **WHEN** the stack is started again and the owner asks again
- **THEN** its tool answers, with no new connection

#### Scenario: A removed package server leaves no process
- **GIVEN** a package server connected on production and called once
- **WHEN** the owner asks Duq to remove it and approves
- **THEN** the service `packages` runs no process of that package

#### Scenario: Pipeline: The requests of a server share one process
- **GIVEN** a session with a package server
- **WHEN** its tools are read and two of them are called
- **THEN** one process was started, and closing the session ends it

#### Scenario: Pipeline: A process that ended is started again
- **GIVEN** a connected package server whose process has ended after a call
- **WHEN** a tool is called again
- **THEN** another process is started, and the call returns the tool's result

#### Scenario: Pipeline: A package that does not start is told
- **GIVEN** a package server titled `Notes` whose process writes `no such package` to its error output and ends
- **WHEN** it is connected
- **THEN** the text is `Notes did not connect: ` and a cause that holds `the package ended: no such package`, and no
  connector is kept

#### Scenario: Pipeline: The end of a session kills what the package started
- **GIVEN** a program run by the service that has started another program
- **WHEN** the core closes the session
- **THEN** both programs have ended

### Requirement: The values a package asks for come from the owner past the model

A required variable of the package without a value SHALL be asked of the owner as the key of a server is, by `/key`,
kept in the secret `connector/<identity>` and given to the server's process. A variable the owner gave a value by its
name SHALL be given with that value, any other with a value with its own; the rest SHALL NOT be given. The value the
owner gave SHALL be neither in the journal nor in the table `connectors`.

#### Scenario: Pipeline: The variables of a process
- **GIVEN** a package with the required variable `A` without a value, `B` with the value `1`, and `C`, neither
  required nor valued, and the owner's value `k` kept for `A`
- **WHEN** a session with its server is opened
- **THEN** of the package's variables its process is given `A=k` and `B=1`

#### Scenario: Pipeline: The owner's values stand in place of the declared ones
- **GIVEN** the connected server of that package
- **WHEN** the owner sends `/key notes B 2` and `/key notes C c`
- **THEN** the next session gives its process `A=k`, `B=2` and `C=c`

#### Scenario: Pipeline: A package waits for every value it requires
- **GIVEN** a package with the required variables `A` and `B` without values
- **WHEN** it is connected, and the owner gives two values by `/key`
- **THEN** the owner is asked for `A`, then for `B`, no process is started before the second answer, and the last
  text says it is connected

### Requirement: The configuration of local-connectors

The core SHALL read `DUQ_PACKAGES_ADDR`, the `host:port` of the service `packages`, and `DUQ_PACKAGES_START_TIMEOUT`,
seconds above zero. `duq packages` SHALL read `DUQ_PACKAGES_GRPC_ADDR`, the `host:port` it serves at,
`DUQ_PACKAGES_DIR`, an absolute path, and `PATH`; `duq packages healthcheck` SHALL read `DUQ_PACKAGES_GRPC_ADDR` and
ask gRPC's health service there. A variable that is absent or of a wrong form SHALL end the program with an error that
names it.

#### Scenario: Pipeline: A wrong variable of the packages stops the program
- **WHEN** the core is started without `DUQ_PACKAGES_ADDR` and with `DUQ_PACKAGES_START_TIMEOUT` equal to `0`, and
  `duq packages` without `DUQ_PACKAGES_GRPC_ADDR` and with `DUQ_PACKAGES_DIR` equal to `packages`
- **THEN** each start fails, and its error names the variable

### Requirement: local-connectors is built of these packages

`internal/connectors/packages` SHALL hold the client and the server of the gRPC service `PackageService` of
`proto/duq/packages/v1`; only `cmd/duq` SHALL import it. `internal/connectors/mcp` SHALL reach it by the port
`connectors.Packages` alone and speak MCP over it by the SDK's `IOTransport`. `internal/child` SHALL hold the start of
a program, and import the standard library and `golang.org/x/sys/unix`.

#### Scenario: Pipeline: The packages are imported by the composition root alone
- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/connectors/packages` anywhere but `cmd/duq`, and in
  `internal/connectors/mcp`

### Requirement: A package is given the switch that starts its server

A named argument without a value SHALL be given to the program as its name alone when it is required and of the format
`boolean`, or when its name without its dashes consists of the words `mcp` and `stdio`, joined by dashes. Any other
argument without a value SHALL be left out, and a required one SHALL keep its package from being run.

#### Scenario: Duq connects a server whose package needs a switch
- **GIVEN** the production installation and a server of the registry whose package declares `--mcp` without a value
- **WHEN** the owner asks Duq to connect it and approves the card
- **THEN** Duq's message says that the server is connected, and names its tools

#### Scenario: Pipeline: The switches of a package are given
- **GIVEN** a package with the arguments `--mcp`, `--mcp-stdio`, the required `--start` of the format `boolean`, the
  optional `--verbose` of the format `boolean`, and the optional `--root`, all without a value
- **WHEN** it is connected
- **THEN** the arguments of the kept package are `--mcp`, `--mcp-stdio` and `--start`
