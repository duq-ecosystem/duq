## ADDED Requirements

### Requirement: A server published as a package is found and connected like any other

`connectors_search` SHALL offer an active server of the registry that has no remote address and has a package of
the type `oci`, `pypi` or `npm` that speaks stdio and whose every required argument has a constant value, and name
the package in its line. `connectors_connect` SHALL connect it by its name, after the owner's `Approve`, and keep
its tools as it keeps any server's.

#### Scenario: Duq connects a server published as an npm package
- **GIVEN** the production installation and a server of the registry published as an npm package that needs no key
- **WHEN** the owner asks Duq in Telegram to connect it and approves the card
- **THEN** Duq answers that it is connected and names its tools, and `/connectors` shows it with `npm`, its
  identifier and its version

#### Scenario: Duq connects a server published as a PyPI package
- **GIVEN** the production installation and a server of the registry published as a PyPI package that needs no key
- **WHEN** the owner asks Duq to connect it and approves the card
- **THEN** Duq answers that it is connected and names its tools

#### Scenario: Pipeline: The search names the package
- **GIVEN** a registry entry `io.example/notes` without a remote, with the npm package `@example/notes` `1.2.0`,
  stdio, and a required secret variable `NOTES_KEY`
- **WHEN** `connectors_search` is called with the query `notes`
- **THEN** its line ends with `(runs on the server: npm @example/notes 1.2.0) (needs a key)`

#### Scenario: Pipeline: The first package Duq can run is chosen
- **GIVEN** an entry with the packages `mcpb`, `npm` and `oci`, in that order, all stdio
- **WHEN** it is read from the registry
- **THEN** its package is the `oci` one

#### Scenario: Pipeline: A package Duq cannot run is not offered
- **GIVEN** entries without a remote whose only package is `mcpb`, speaks `streamable-http`, or has a required
  argument without a value
- **WHEN** the registry is searched
- **THEN** none of them is returned

#### Scenario: Pipeline: A server with an address is connected by its address
- **GIVEN** an entry with a `streamable-http` remote and an npm package
- **WHEN** it is connected
- **THEN** the kept connector has the address and no package

### Requirement: The server runs in a container of its own on the server

Duq SHALL run a connected package through the server's node as one container: an npm package by `npx` in the image
`DUQ_CONNECTORS_NODE_IMAGE`, a PyPI package by `uvx` in `DUQ_CONNECTORS_UV_IMAGE`, an image as itself. The
container SHALL have no capability, the bounds of the node's configuration, no file of the host and no route to
the stack. The publisher's runtime arguments SHALL NOT be obeyed.

#### Scenario: A tool of a package server answers
- **GIVEN** the package server connected on production
- **WHEN** the owner asks Duq for something its tools answer, on each engine
- **THEN** the journal holds the call of its tool and the result, and `docker ps` on the server shows one container
  with the label `duq.connector` of that server

#### Scenario: Pipeline: The command of a container
- **GIVEN** the bounds `1`, `2g` and `256`, and a program of the connector `notes` with the image `img`, the command
  `npx --yes @example/notes@1.2.0 serve` and the variable `NOTES_KEY=k`
- **WHEN** the node builds its command
- **THEN** the arguments are `run --rm -i --init --security-opt no-new-privileges --cap-drop ALL --cpus 1 --memory
  2g --pids-limit 256 --label duq.connector=notes --volume duq-connector-notes:/cache --env npm_config_cache=/cache
  --env UV_CACHE_DIR=/cache --env NOTES_KEY img npx --yes @example/notes@1.2.0 serve`, and `NOTES_KEY=k` is in the
  environment of the command and in no argument

#### Scenario: Pipeline: The program of each package type
- **GIVEN** the packages npm `@example/notes` `1.2.0` with the positional argument `serve`, PyPI `notes-mcp` `0.3.1`
  with the named argument `--mode fast`, and the image `ghcr.io/example/notes` `2.0.0`
- **WHEN** their programs are made
- **THEN** the commands are `npx --yes @example/notes@1.2.0 serve` in the node image,
  `uvx --from notes-mcp==0.3.1 notes-mcp --mode fast` in the uv image, and no command in `ghcr.io/example/notes:2.0.0`

#### Scenario: Pipeline: The input and the output pass the link
- **GIVEN** a node connected to the core whose program repeats what it reads
- **WHEN** the core runs the program on it, writes `ping`, and closes it
- **THEN** the core reads `ping`, the node's program is stopped, and a read returns the end

#### Scenario: Pipeline: The node runs a container
- **GIVEN** the real Docker and the node image
- **WHEN** the node is asked for a program that repeats its input, is written a line, and is stopped
- **THEN** the line comes back, and no container with the label is left

#### Scenario: Pipeline: A name that is not a connector's is refused
- **WHEN** the node is asked for a program of the connector `--privileged`
- **THEN** it answers with an error and runs nothing

### Requirement: The container is started when needed and again after a restart

The container of a server SHALL be started when its tools are first read or called, within
`DUQ_CONNECTORS_START_TIMEOUT`, and kept for the calls that follow. After the core restarts, or the container ends,
the next call SHALL start it again from what Postgres keeps. A node that is not connected SHALL be told as
`<title> runs on the server, and the server's node is not connected.`.

#### Scenario: A package server answers after a restart
- **GIVEN** the package server connected on production
- **WHEN** the core is restarted and the owner asks again
- **THEN** its tool answers, with no new connection

#### Scenario: Pipeline: The calls of a server share one program
- **GIVEN** a connected package server
- **WHEN** two of its tools are called one after another
- **THEN** the node was asked for one program

#### Scenario: Pipeline: A program that ended is started again
- **GIVEN** a connected package server whose program has ended after a call
- **WHEN** a tool is called
- **THEN** the node is asked for a new program, and the call returns the tool's result

#### Scenario: Pipeline: A node that is not connected is told
- **GIVEN** a kept package server titled `Notes` and no node connected
- **WHEN** one of its tools is called
- **THEN** the result is the error `Notes runs on the server, and the server's node is not connected.`

### Requirement: The values a package asks for come from the owner past the model

A required environment variable without a declared value SHALL be asked from the owner by `/key`, as a server's key
is, kept in the secret `connector/<name>`, and given to the container only. A variable with a declared value SHALL
be given with it. No value SHALL appear in the journal, the table `connectors` or the arguments of a command.

#### Scenario: A package server that needs a key is connected after the key
- **GIVEN** the production installation and a server of the registry published as a package with one required
  secret variable
- **WHEN** the owner has Duq connect it, sends `/key <name> <key>` with a real key, and asks for something its tools
  answer
- **THEN** Duq first answers that it needs a key, then that it is connected, and its tool answers

#### Scenario: Pipeline: The variables of a program
- **GIVEN** a package with the required variable `A` without a value, `B` with the value `1`, and `C`, neither
  required nor valued, and the owner's value `k` kept for `A`
- **WHEN** its program is made
- **THEN** the variables are `A=k` and `B=1`

#### Scenario: Pipeline: A package waits for every value it requires
- **GIVEN** a package with the required variables `A` and `B` without values
- **WHEN** it is connected, and `/key` is sent twice
- **THEN** the first two answers name `A`, then `B`, as needed, the node is asked for no program before the second
  key, and the third answer says it is connected

### Requirement: Removing the connector removes what ran it

Removing a package server SHALL stop its container, remove its cache volume, and delete its secret.

#### Scenario: A removed package server leaves nothing on the server
- **GIVEN** the package server connected on production, with its container running
- **WHEN** the owner sends `/connectors remove <name>`
- **THEN** `docker ps --all` shows no container with its label, and `docker volume ls` no volume
  `duq-connector-<name>`

#### Scenario: Pipeline: Removing asks the node to forget
- **GIVEN** a connected package server `notes` with an open program
- **WHEN** it is removed
- **THEN** the program is closed, the node is asked to forget `notes`, and the secret `connector/notes` is gone

#### Scenario: Pipeline: A node that starts removes what an earlier one left
- **GIVEN** the real Docker and a running container with the label `duq.connector=old`
- **WHEN** the node starts
- **THEN** that container is gone
