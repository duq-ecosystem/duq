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

### Requirement: The server runs in a container of its own, started by the runner

The stack SHALL run the service `runner`, ToolHive, reachable by the core only. Duq SHALL have it run a connected
package as a workload named `duq-<connector>`: an npm package as `npx://<identifier>@<version>`, a PyPI package as
`uvx://<identifier>@<version>`, an image as itself, and SHALL talk to the server at the address the runner gives
it. The publisher's runtime arguments SHALL NOT be obeyed.

#### Scenario: A tool of a package server answers
- **GIVEN** the package server connected on production
- **WHEN** the owner asks Duq for something its tools answer, on each engine
- **THEN** the journal holds the call of its tool and the result, and `docker ps` on the server shows one container
  of the workload `duq-<connector>`

#### Scenario: Pipeline: The workload of each package type
- **GIVEN** the packages npm `@example/notes` `1.2.0` with the positional argument `serve`, PyPI `notes-mcp` `0.3.1`
  with the named argument `--mode fast`, and the image `ghcr.io/example/notes` `2.0.0`
- **WHEN** their workloads are made
- **THEN** the images are `npx://@example/notes@1.2.0` with the arguments `serve`, `uvx://notes-mcp@0.3.1` with
  `--mode fast`, and `ghcr.io/example/notes:2.0.0` with none

#### Scenario: Pipeline: The connector is kept at the workload's address
- **GIVEN** a runner that answers the creation of `duq-notes` with the port `18001` and then the status `running`
- **WHEN** `notes` is connected
- **THEN** the kept connector has the address `http://runner:18001/mcp`, and its tools are read from it

#### Scenario: Pipeline: The runner of the stack runs a package
- **GIVEN** the stack on the real Docker Compose
- **WHEN** a workload of an npm server is created through the client, and its tools are listed
- **THEN** the service `runner` is healthy, the list holds the server's tools, and no port of the runner is
  published on the machine

#### Scenario: Pipeline: A server that does not start in time is told
- **GIVEN** a runner whose workload stays `starting` past `DUQ_CONNECTORS_START_TIMEOUT`
- **WHEN** it is connected
- **THEN** the text names the server and that it did not start, and no tool is kept

### Requirement: A package server is brought back when it does not run

Before it talks to a package server Duq SHALL ask the runner for the workload's status, SHALL have it restarted when
it does not run, and SHALL have it created again from what Postgres keeps when the runner does not know it. A runner
that does not answer SHALL be told as `<title> runs on the server, and the runner does not answer.`.

#### Scenario: A package server answers after a restart
- **GIVEN** the package server connected on production
- **WHEN** the stack is restarted and the owner asks again
- **THEN** its tool answers, with no new connection

#### Scenario: Pipeline: A workload that does not run is restarted
- **GIVEN** a connected package server whose workload has the status `unhealthy`
- **WHEN** a tool is called
- **THEN** the runner is asked to restart it, and the call returns the tool's result

#### Scenario: Pipeline: A workload the runner lost is created again
- **GIVEN** a connected package server `notes` with the kept value `k` of `NOTES_KEY`, and a runner that does not
  know `duq-notes`
- **WHEN** a tool is called
- **THEN** the runner is asked to create `duq-notes` with the package and `NOTES_KEY=k`

#### Scenario: Pipeline: The restart of the runner is survived
- **GIVEN** the stack on the real Docker Compose with a workload created and its tools listed
- **WHEN** the service `runner` is restarted, and the workload is restarted through the client
- **THEN** its tools are listed again at the same address

#### Scenario: Pipeline: A runner that does not answer is told
- **GIVEN** a kept package server titled `Notes` and a runner that does not answer
- **WHEN** one of its tools is called
- **THEN** the result is the error `Notes runs on the server, and the runner does not answer.`

### Requirement: The values a package asks for come from the owner past the model

A required environment variable without a declared value SHALL be asked from the owner by Duq's question, as a
server's key is, kept in the secret `connector/<name>`, and given to the runner with the workload. A variable with
a declared value SHALL be given with it. No value SHALL appear in the journal or the table `connectors`.

#### Scenario: A package server that needs a key is connected after the key
- **GIVEN** the production installation and a server of the registry published as a package with one required
  secret variable
- **WHEN** the owner has Duq connect it, answers Duq's question with a real key, and asks for something its tools
  answer
- **THEN** Duq first asks for the key, then answers that the server is connected, and its tool answers

#### Scenario: Pipeline: The variables of a workload
- **GIVEN** a package with the required variable `A` without a value, `B` with the value `1`, and `C`, neither
  required nor valued, and the owner's value `k` kept for `A`
- **WHEN** its workload is made
- **THEN** the variables are `A=k` and `B=1`

#### Scenario: Pipeline: A package waits for every value it requires
- **GIVEN** a package with the required variables `A` and `B` without values
- **WHEN** it is connected, and the owner answers two questions
- **THEN** the questions name `A`, then `B`, the runner is asked for no workload before the second answer, and the
  last text says it is connected

### Requirement: Removing the connector removes what ran it

Removing a package server SHALL delete its workload and its secret.

#### Scenario: A removed package server leaves no container
- **GIVEN** the package server connected on production, with its container running
- **WHEN** the owner asks Duq to remove it and approves
- **THEN** `docker ps --all` on the server shows no container of the workload `duq-<connector>`

#### Scenario: Pipeline: Removing deletes the workload
- **GIVEN** a connected package server `notes`
- **WHEN** it is removed
- **THEN** the runner is asked to delete `duq-notes`, and the secret `connector/notes` is gone
