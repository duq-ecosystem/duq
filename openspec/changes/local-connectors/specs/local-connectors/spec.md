## ADDED Requirements

### Requirement: A server published as a package is found and connected like any other

`connectors_search` SHALL offer an active server of the registry that has no remote address and has a package of
the type `pypi` or `npm` that speaks stdio and whose every required argument has a constant value, and name
the package in its line. `connectors_connect` SHALL connect it by its name, after the owner's `Approve`, and keep
its tools as it keeps any server's.

#### Scenario: Duq connects a server published as an npm package
- **GIVEN** the production installation and a server of the registry published as an npm package that needs no key
- **WHEN** the owner asks Duq in Telegram to connect it and approves the card
- **THEN** Duq's message says that the server is connected and how many tools it has, and `/connectors` shows it
  with `npm`, its identifier and its version

#### Scenario: Duq connects a server published as a PyPI package
- **GIVEN** the production installation and a server of the registry published as a PyPI package that needs no key
- **WHEN** the owner asks Duq to connect it and approves the card
- **THEN** Duq's message says that the server is connected and how many tools it has

#### Scenario: Pipeline: The search names the package
- **GIVEN** a registry entry `io.example/notes` without a remote, with the npm package `@example/notes` `1.2.0`,
  stdio, and a required secret variable `NOTES_KEY`
- **WHEN** `connectors_search` is called with the query `notes`
- **THEN** its line ends with `(runs beside Duq: npm @example/notes 1.2.0) (needs a key) (not checked by Duq)`

#### Scenario: Pipeline: The card of a package server names what will run
- **GIVEN** that entry, titled `Notes`
- **WHEN** the model calls `connectors_connect` with `io.example/notes`
- **THEN** the card is `Connect Notes — runs beside Duq: npm @example/notes 1.2.0`, `Asks for: NOTES_KEY` and
  `Not checked by Duq.`
- **AND** when the registry answers another version after the card, the approved call runs `1.2.0`

#### Scenario: Pipeline: The first package Duq can run is chosen
- **GIVEN** an entry with the packages `mcpb`, `npm` and `pypi`, in that order, all stdio
- **WHEN** it is connected
- **THEN** the kept connector's package is the `pypi` one

#### Scenario: Pipeline: A package Duq cannot run is not offered
- **GIVEN** entries without a remote whose only package is `mcpb` or `oci`, speaks `streamable-http`, or has a required
  argument without a value
- **WHEN** `connectors_search` is called with a query that matches each of them
- **THEN** none of them has a line

#### Scenario: Pipeline: A server with an address is connected by its address
- **GIVEN** an entry with a `streamable-http` remote and an npm package
- **WHEN** it is connected
- **THEN** the kept connector has the address and no package

### Requirement: The core runs the server as a process of its own

The image SHALL carry `npx` and `uvx`. The core SHALL run a connected package as one child process over the MCP
SDK's stdio transport: an npm package by `npx --yes <identifier>@<version>`, a PyPI package by
`uvx --from <identifier>==<version> <identifier>`, each with the package's arguments. The process SHALL be given
only `PATH`, `HOME`, the cache directories and the package's variables. The publisher's runtime arguments SHALL NOT
be obeyed.

#### Scenario: A tool of a package server answers
- **GIVEN** the package server connected on production
- **WHEN** the owner asks Duq for something its tools answer, on each engine
- **THEN** the journal holds the call of its tool and the result

#### Scenario: Pipeline: The command of each package type
- **GIVEN** the packages npm `@example/notes` `1.2.0` with the positional argument `serve`, and PyPI `notes-mcp`
  `0.3.1` with the named argument `--mode fast`
- **WHEN** their commands are made
- **THEN** they are `npx --yes @example/notes@1.2.0 serve` and `uvx --from notes-mcp==0.3.1 notes-mcp --mode fast`

#### Scenario: Pipeline: The process is given none of the core's variables
- **GIVEN** a core whose environment holds `DUQ_STORE_KEY`, and a package with the variable `NOTES_KEY=k`
- **WHEN** the environment of its process is made
- **THEN** it holds `PATH`, `HOME`, `npm_config_cache`, `UV_CACHE_DIR` and `NOTES_KEY=k`, and nothing else

#### Scenario: Pipeline: The image runs both kinds of package
- **GIVEN** the stack on the real Docker Compose
- **WHEN** the core connects a small npm server and a small PyPI server
- **THEN** the tools of each are listed, and `node`, `npx`, `uv` and `uvx` answer `--version` in the image

### Requirement: The process is started when needed and again after it ends

The process of a server SHALL be started at the first call of the server, within `DUQ_CONNECTORS_START_TIMEOUT`,
and serve the calls that follow. After the core restarts, or the process ends, the next call SHALL start it again
from what Postgres keeps. A process that does not start SHALL be told as
`<title> did not start: <the last line of its error output>`.

#### Scenario: A package server answers after a restart
- **GIVEN** the package server connected on production
- **WHEN** the stack is restarted and the owner asks again
- **THEN** its tool answers, with no new connection

#### Scenario: Pipeline: The calls of a server share one process
- **GIVEN** a connected package server
- **WHEN** two of its tools are called one after another
- **THEN** one session was opened

#### Scenario: Pipeline: A process that ended is started again
- **GIVEN** a connected package server whose session has ended after a call
- **WHEN** a tool is called
- **THEN** a new session is opened, and the call returns the tool's result

#### Scenario: Pipeline: A server that does not start is told
- **GIVEN** a package server titled `Notes` whose process ends at once with the error line `no such package`
- **WHEN** it is connected
- **THEN** the text is `Notes did not start: no such package`, and no tool is kept

### Requirement: The values a package asks for come from the owner past the model

A required environment variable without a declared value SHALL be asked from the owner as a server's key
is, kept in the secret `connector/<name>`, and given to the server's process only. A variable with
a declared value SHALL be given with it. No value SHALL appear in the journal or the table `connectors`.

#### Scenario: A package server that needs a key is connected after the key
- **GIVEN** the production installation and a server of the registry published as a package with one required
  secret variable
- **WHEN** the owner has Duq connect it, gives a real key as Duq asks for it, and asks for something its tools
  answer
- **THEN** Duq first asks for the key, then answers that the server is connected, and its tool answers

#### Scenario: Pipeline: The variables of a process
- **GIVEN** a package with the required variable `A` without a value, `B` with the value `1`, and `C`, neither
  required nor valued, and the owner's value `k` kept for `A`
- **WHEN** the environment of its process is made
- **THEN** of the package's variables it holds `A=k` and `B=1`

#### Scenario: Pipeline: A package waits for every value it requires
- **GIVEN** a package with the required variables `A` and `B` without values
- **WHEN** it is connected, and the owner gives two values
- **THEN** the owner is asked for `A`, then for `B`, no process is started before the second answer, and the
  last text says it is connected

### Requirement: Removing the connector ends its process

Removing a package server SHALL end its process and delete its secret.

#### Scenario: A removed package server leaves no process
- **GIVEN** the package server connected on production and called once
- **WHEN** the owner asks Duq to remove it and approves
- **THEN** the processes of the core's container hold none of that package

#### Scenario: Pipeline: Removing closes the session
- **GIVEN** a connected package server `notes` with an open session
- **WHEN** it is removed
- **THEN** the session is closed, and the secret `connector/notes` is gone

### Requirement: The configuration of local-connectors

The core SHALL read `DUQ_CONNECTORS_DIR`, an absolute path, the directory of the caches of npm and uv and the
working directory of a package server's process, and `DUQ_CONNECTORS_START_TIMEOUT`, in seconds above zero, the
bound of a process's start. Neither has a default in code: the core SHALL NOT start without one of them or with a
refused value, and its error SHALL name the variable.

#### Scenario: Pipeline: A wrong variable of the package servers stops the core
- **WHEN** the core is started without `DUQ_CONNECTORS_DIR`, with `DUQ_CONNECTORS_DIR` equal to `connectors`, and
  with `DUQ_CONNECTORS_START_TIMEOUT` equal to `0`
- **THEN** each start fails, and its error names the variable
