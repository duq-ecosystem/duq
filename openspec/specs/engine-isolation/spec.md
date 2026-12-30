# engine-isolation Specification

## Purpose

A vendor's runtime, the program of somebody else that a subscription engine starts, runs in a container of its own:
apart from Duq's database and keys, with its own sign-in. The core reaches it through the engine port.

## Requirements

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
- **THEN** it exits with 3 and prints nothing to standard error

### Requirement: The runtime's container holds nothing of Duq, verified on the stack
The service `engine` SHALL be given no address or password of the database, no `DUQ_STORE_KEY` and no key of a
channel, a provider or a node, and SHALL be on a network of its own with the core, with no route to Postgres.

#### Scenario: The runtime's container holds nothing of Duq
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose exec engine env` is read, and the names `duq` and `postgres` are resolved inside the
  service `engine`
- **THEN** the environment holds only the variables `DUQ_ENGINE*` of Duq, and the first name resolves and the other
  does not

### Requirement: A failure of a step stays in its step

An error a step's tool returns from the core SHALL end the step at once with that error, on every engine adapter.
An error of a tool that ends after its step ended SHALL be logged and SHALL NOT fail a later step. An adapter SHALL
name the exit of its runtime only for an error of its connection.

#### Scenario: Pipeline: A late error of a tool does not fail the next step

- **WHEN** a tool of one step returns an error after the next step started
- **THEN** the next step takes no error

#### Scenario: Pipeline: A step's tools are called with the arguments journaled

- **WHEN** the model calls a tool with blank arguments on the native engine
- **THEN** the provider is called with the empty object the step's tool part holds

#### Scenario: Pipeline: A tool that fails in the core ends the step of a runtime at once

- **GIVEN** a kept runtime whose step calls a tool for which the provider returns the error `E`, and which then goes
  on until it is stopped
- **WHEN** the step runs with a time limit of a minute
- **THEN** the step returns `E` and not the timeout's error, and the runtime is stopped

### Requirement: A runtime's standard error has no bound of a line

A line of a runtime's standard error of any length SHALL be read and logged, and SHALL NOT close the reading.

#### Scenario: Pipeline: A long line of standard error is read whole

- **WHEN** a runtime writes a line longer than 64 KiB to its standard error and then another line
- **THEN** both lines are logged

#### Scenario: A tool answers after its approval on a vendor's runtime

- **WHEN** the owner asks for a tool of a connected server on the engine of a vendor's CLI and approves its card
- **THEN** Duq answers with the tool's result

### Requirement: The engine is closed after its steps

The service of a vendor's runtime SHALL close its engine only after every step it serves has returned, and in one
place. It SHALL open its listener before it builds its engine. `SIGTERM` or `SIGINT` SHALL end it with the status
0 whenever it comes, before the service serves included; an error of its server that comes first SHALL end it with
the status 1 and that error.

#### Scenario: Pipeline: A stop waits for the step

- **WHEN** the engine's service is stopped while a step runs
- **THEN** the engine is closed after that step returned

#### Scenario: Pipeline: A service stopped before it serves ends without an error

- **GIVEN** a valid configuration of `duq engine`, a listener in memory, and a context that has ended
- **WHEN** the command `engine` is called through the program's function with that context
- **THEN** it returns without an error, and the listener is closed

#### Scenario: Pipeline: A service whose listener fails ends with its error

- **GIVEN** a valid configuration of `duq engine` and a listener whose `Accept` fails with `broken`
- **WHEN** `duq engine` is called through the program's function
- **THEN** it returns 1, and standard error is one line that holds `broken`

#### Scenario: The service of the runtime stops with the status 0

- **GIVEN** the production installation on an engine with a runtime
- **WHEN** the service is stopped with `docker compose stop engine` and started again with
  `docker compose up -d --wait`
- **THEN** `docker compose ps --all` showed the stopped service as `Exited (0)`, and the owner's next message is
  answered

### Requirement: No text is decided once

A reply without tool parts whose answer has no text but white space SHALL fail its turn with
`the engine returned no text.`, decided by the application for every engine. A reply that holds tool parts and no
text but white space SHALL send the owner nothing: only the cards of the calls it gated are shown, and its turn
ends with `answer.withheld`.

#### Scenario: Pipeline: An answer of white space fails the turn

- **WHEN** an engine's reply to a step without tool parts has the text of a line break and spaces
- **THEN** the turn fails with `the engine returned no text.`, and nothing is sent as an answer

#### Scenario: Pipeline: A reply of tool calls without text sends only the card

- **GIVEN** an agent with a tool `delete_note` (`Consequences` true)
- **WHEN** the owner sends a message, and the engine's reply holds the call of `delete_note` and no text
- **THEN** the channel is sent no text, the card of `delete_note` is shown, and the turn's journal holds
  `model.replied`, `approval.requested`, `turn.finished` without an error, `approval.shown` and `answer.withheld`

#### Scenario: A turn the model ends with a tool call and no words shows only the card

- **GIVEN** the production installation
- **WHEN** the owner asks Duq to call a tool with consequences and to write nothing else
- **THEN** the owner receives the card with `Approve` and `Reject` and no other message, and the turn's row after
  `approval.shown` is `answer.withheld`

#### Scenario: The owner is answered on the runtime's service

- **WHEN** the new version is deployed and the owner sends a message
- **THEN** Duq answers

### Requirement: A vendor's runtime runs in a container of its own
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

### Requirement: The runtime's container is given nothing of Duq
The service `engine` SHALL be given no address or password of the database, no `DUQ_STORE_KEY` and no key of a
channel, a provider or a node: of Duq's variables only `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`,
`DUQ_ENGINE_TIMEOUT` and `DUQ_ENGINE_GRPC_ADDR`. It SHALL be on the one network `runtime`, which it shares with the
core alone, with no route to Postgres.

#### Scenario: The runtime's container reaches the core and not the database
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose exec engine env` is read, and the names `duq` and `postgres` are resolved inside the
  service `engine`
- **THEN** the environment holds of Duq's variables exactly the five, and the first name resolves and the second
  does not

### Requirement: The Antigravity engine runs the Antigravity CLI
The adapter `antigravity` SHALL keep one process `<runtime> acp --cli_dir_name=duq --agent duq
--include-default-customizations=false` between steps, spoken to in the Agent Client Protocol, and SHALL start
another when the system text, the bridge's address or the offered tools differ. Before a start it SHALL write the
agent file `duq`, with the system text, `excludeDefaultComponents: true`, no built-in tool and no MCP server, and
the settings `{"toolPermission":"strict"}`.

#### Scenario: Core answers through the Antigravity engine
- **GIVEN** a running core with the engine `antigravity` and a signed-in runtime
- **WHEN** the owner sends two messages, one after the other's answer
- **THEN** both are answered, by the same process `agy`, and the data of `model.replied` holds the token counts the
  runtime reported and a session that is not empty

#### Scenario: Pipeline: Another description of a tool starts another runtime
- **GIVEN** two offers of one tool that differ in the tool's description
- **WHEN** the adapter asks whether the runtime started for the first serves the second
- **THEN** it does not

### Requirement: The Antigravity engine names Duq's MCP server in every session request
Every session request of the adapter, new or loaded, SHALL name Duq's MCP server `duq` at the bridge's address with
its `Authorization` header when the step offers tools, and no MCP server otherwise. The session request SHALL be the
one place the runtime is given the server: the agent file names none, and the bridge's `Authorization` value is
written to no file of the Antigravity runtime.

#### Scenario: Pipeline: A session request names Duq's MCP server only when tools are offered
- **GIVEN** a step that offers `read_note` in a named session, a step that offers it in a new session, and a step
  that offers no tool
- **WHEN** the adapter opens the session of each
- **THEN** the first two requests name the server `duq` at the bridge's address with the bridge's `Authorization`
  header, the third names none, and the agent file written for each names no MCP server and holds no
  `Authorization`

### Requirement: The Antigravity engine allows only the tools Duq offers
The adapter SHALL answer a permission request `allow once` only for a call of a tool the step offers, and
`reject once` for every other. A call is of an offered tool when its name is the tool's behind `mcp_duq_`, the one
form in which the runtime names a tool of Duq's server. A rejected call SHALL NOT fail the step: the runtime tells
the model, and the step goes on to the model's next answer (`engine-native`).

#### Scenario: Pipeline: A built-in tool of the runtime is rejected
- **GIVEN** a prompt of the adapter that offers the tool `read_note`
- **WHEN** the runtime asks permission for `mcp_duq_read_note`, and for its own tool `run_command`
- **THEN** the first is answered with the option of the kind `allow_once` and the second with `reject_once`

#### Scenario: Pipeline: A tool of Duq named behind the server's prefix is allowed when offered
- **GIVEN** a prompt of the adapter that offers the tool `read_note`
- **WHEN** the runtime asks permission for `mcp_duq_read_note` and calls it, asks permission for
  `mcp_duq_delete_note`, and then writes `Done.`
- **THEN** the first is allowed and the second rejected, and the step returns the reply with the call of
  `read_note`, its response and the text `Done.`

#### Scenario: Owner lists the connectors on the Antigravity engine
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner asks Duq in Telegram to list the connected servers
- **THEN** Duq answers with the list of `connectors_list`, and the log of the service `engine` holds no record
  `tool rejected` of that turn

### Requirement: The Antigravity engine logs the name of a tool it rejects
Each permission request the adapter answers with `reject once` SHALL be logged, through the adapter's logger, at the
level warn as `tool rejected` with the attribute `tool`, the name of the call, and none of its arguments, so that the
form in which the runtime names a call is seen in the core's log.

#### Scenario: Pipeline: A rejected tool is logged by its name
- **GIVEN** a prompt of the adapter that offers the tool `read_note`
- **WHEN** the runtime asks permission for `mcp__other__read_note` with the input `{"path":"a.md"}`
- **THEN** the adapter logs one record at the level warn, `tool rejected`, whose only attribute is `tool` with the
  value `mcp__other__read_note`

### Requirement: The Antigravity engine names the failures of the runtime
A session request answered with the code -32000 SHALL fail the step with the signed-out error and stop the runtime.
A prompt that ends without usage SHALL fail with `the engine reported no usage.`, followed by ` The Antigravity CLI
said: <chunk>` only when its last message chunk begins with `⚠`, the runtime's mark. A connection error after the
runtime exited SHALL be `the engine exited: <status>`; any other answer SHALL be its message with its data.

#### Scenario: A signed-out Antigravity runtime is told to the owner
- **GIVEN** a running core with the engine `antigravity` whose runtime's sign-in was removed
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`

#### Scenario: A runtime ended while it answers is told without the answer's words
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner asks for an essay of a thousand words, and the runtime's process is sent `SIGTERM` while the
  answer is being written
- **THEN** the owner receives `Turn failed: the engine reported no usage.` and no word of the essay after it

#### Scenario: Pipeline: A prompt the runtime ends while the model writes fails without the model's words
- **GIVEN** the recording `terminated`, in which the runtime, sent `SIGTERM`, answers the prompt `end_turn` without
  usage after 55 message chunks of the model's essay
- **WHEN** a step runs on it
- **THEN** the step fails with the error `the engine reported no usage.`

#### Scenario: Pipeline: A prompt without usage and without words is the bare error
- **GIVEN** the recording `terminated-thinking`, in which the runtime, sent `SIGTERM`, answers the prompt `end_turn`
  without usage after one thought chunk and no message chunk
- **WHEN** a step runs on it
- **THEN** the step fails with the error `the engine reported no usage.`

#### Scenario: Pipeline: A prompt without usage fails with the runtime's last words
- **GIVEN** the recording `failed`, in which the runtime, cut off from its network after an answered prompt, writes
  the message chunk `\n⚠ There was a network issue connecting to the server, please try again.\n` and answers the
  next prompt `end_turn` without usage
- **WHEN** two steps run on it
- **THEN** the first is answered, and the second fails with `the engine reported no usage. The Antigravity CLI said:
  ⚠ There was a network issue connecting to the server, please try again.`

### Requirement: engine-isolation is built of these packages
The capability SHALL be built of `internal/engine/remote` (the engine port over gRPC), `internal/credentials/file`
(a runtime's sign-in in a file), `internal/engine/antigravity` (the adapter of the Antigravity CLI),
`proto/duq/engine/v2` with its generated `internal/gen/duq/engine/v2`, and the commands `duq engine` and `duq engine
healthcheck` of `cmd/duq`, each package with one strict depguard rule.

#### Scenario: Pipeline: The linter holds the import rules of engine-isolation
- **WHEN** the pipeline runs `golangci-lint run`
- **THEN** it passes, and an import added to one of these packages that its rule does not allow fails it

### Requirement: The package internal/engine/remote carries the engine port over gRPC
`internal/engine/remote` SHALL hold `Client`, an `engine.Engine` over a connection, and `Server`, which serves an
`engine.Engine`, and the conversion of the port's values to and from the messages of `proto/duq/engine/v2`. It SHALL
import the standard library, `google.golang.org/grpc`, `internal/gen/duq/engine/v2`, `internal/engine`,
`internal/dialog` and `internal/tools`, and no adapter. Only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The remote engine imports no adapter
- **WHEN** a file of `internal/engine/remote` imports `internal/engine/adapter` or an engine adapter
- **THEN** the linter fails the pipeline

### Requirement: The package internal/credentials/file keeps a runtime's sign-in
`internal/credentials/file` SHALL offer the file `credential` of the engine's directory as the port `adapter.Credentials`, written whole by `atomicfile.Write` with the mode 0600. It SHALL import the standard
library, `internal/atomicfile` and `internal/engine/adapter`; only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The file of a sign-in is imported by the composition root only
- **WHEN** a file outside `cmd/duq` imports `internal/credentials/file`
- **THEN** the linter fails the pipeline

### Requirement: The package internal/engine/antigravity is the adapter of the Antigravity CLI
`internal/engine/antigravity` SHALL hold the adapter `antigravity`: the runtime's command, its agent and settings
files, the ACP client with its permission answers, and the sign-in by the CLI's own commands. It SHALL import the
standard library, `github.com/coder/acp-go-sdk`, `internal/engine`, `adapter`, `step`, `process`, `mcpbridge`,
`transcript`, `internal/dialog`, `internal/tools` and `internal/atomicfile`. Only the registry SHALL import it.

#### Scenario: Pipeline: The ACP library is used by the Antigravity adapter only
- **WHEN** a file outside `internal/engine/antigravity` imports `github.com/coder/acp-go-sdk`
- **THEN** the linter fails the pipeline

### Requirement: The client and the server of the remote engine
The client `remote.NewClient` builds over a gRPC connection SHALL be an `engine.Engine` whose `Step` fails with
`engine.ErrUnreachable` when gRPC finds the call `Unavailable` and whose `Close` closes that connection. The server
of `remote.NewServer` SHALL serve `Run` from the engine it is given and SHALL return from `Run` only after the
goroutine that reads the stream has ended. A `Failure` SHALL carry the error's text; a tool result no call waits for
SHALL end the stream with `InvalidArgument`.

#### Scenario: Pipeline: A tool result nobody waits for ends the step
- **GIVEN** an engine served over gRPC whose step waits for a tool call's result
- **WHEN** the stream brings a tool result with an identifier no call has
- **THEN** the step ends with an error, and the tool call returns it

#### Scenario: Pipeline: The handler of a step returns after its reader
- **GIVEN** an engine served over gRPC whose step replies at once
- **WHEN** a step runs through the client, and another step fails
- **THEN** in both the server's `Run` returns only after its reading of the stream has ended

#### Scenario: Pipeline: Closing the remote client closes its connection
- **GIVEN** a client of the engine service over a connection
- **WHEN** the client is closed
- **THEN** the connection's state is `Shutdown`

### Requirement: What engine-isolation stores
The capability SHALL store no row. On the volume `engine-data`, mounted into the service `engine` alone at the
engine's directory, it SHALL keep the file `credential`, mode 0600, what the sign-in of an engine with a runtime
handed to Duq, and, written by the Antigravity CLI itself under its `HOME`, that CLI's own sign-in. The store of
secrets SHALL hold no row `engine/<adapter>` of an adapter with a runtime.

#### Scenario: The sign-in of a runtime is on its volume only
- **GIVEN** the production installation signed in on the engine `claude`
- **WHEN** the volume `engine-data` is listed, and the names of the table `secrets` are read
- **THEN** the volume holds the file `credential` with the mode 0600, and no name begins with `engine/claude`

### Requirement: The configuration of engine-isolation
`duq engine` SHALL read `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND` (path of the runtime's executable), `DUQ_ENGINE_DIR`,
`DUQ_ENGINE_TIMEOUT`, `DUQ_ENGINE_GRPC_ADDR` (address it serves at) and `PATH`; the core, for an engine with a
runtime, `DUQ_ENGINE_ADDR`. Each is a string refused when empty, the timeout whole seconds above zero. Compose reads
`DUQ_ENGINE_RUNTIME`, the executable's path on the host. None has a default in code.

#### Scenario: Pipeline: The core of a runtime's engine refuses to start without the service's address
- **WHEN** the core is started with `DUQ_ENGINE=claude` and no `DUQ_ENGINE_ADDR`
- **THEN** it exits with a non-zero code and its error names `DUQ_ENGINE_ADDR`

#### Scenario: Pipeline: An address the service cannot listen at is named
- **WHEN** `duq engine` is started with a `DUQ_ENGINE_GRPC_ADDR` it cannot listen at
- **THEN** it exits with 1 and its error begins with `duq: DUQ_ENGINE_GRPC_ADDR:`

### Requirement: The remote client runs a step's tool calls one after the other
The client SHALL run a step's tool calls on the caller's provider one after the other, in the order they arrive:
the agent's gate records its approvals in that order and takes no calls at once.

#### Scenario: Pipeline: The caller's provider is given one tool call at a time
- **GIVEN** an engine served over gRPC whose step calls two tools, the second after the first has returned
- **WHEN** the step runs through the client
- **THEN** the caller's provider is given the first call and then the second

### Requirement: The libraries of engine-isolation and the one tool call in flight
The capability SHALL use `google.golang.org/grpc` with its health service and `google.golang.org/protobuf`, the
code of `internal/gen` generated by Buf, and `github.com/coder/acp-go-sdk` for the Agent Client Protocol. Written by
hand SHALL be only the conversion between the port's values and the proto messages and the handing of a tool
result on the stream of `Run` to the one tool call in flight, named by its identifier, which gRPC does not give for
calls that run the other way.

#### Scenario: Pipeline: Each tool call of a served step returns the result of its own tool
- **GIVEN** an engine served over gRPC whose step calls two tools, the second after the first has returned
- **WHEN** the step runs through the client, whose provider answers each call with content of its own
- **THEN** each call of the served step returns the result of its own tool

### Requirement: A usage update of the Antigravity runtime that names no counts fails the step
A usage update of the running prompt that holds `_meta.antigravity` SHALL hold `turnUsage` under it, as every
recorded one does. One without `turnUsage` SHALL fail the step with `the Antigravity CLI reported a usage update
without its turn usage.`, and one whose value cannot be read with the error of reading it; neither is counted as a
usage of zero. A usage update without `_meta.antigravity` is dropped, as before.

#### Scenario: Pipeline: A usage update of the Antigravity runtime without its turn usage fails the step
- **GIVEN** a runtime that sends, during a prompt, a usage update whose `_meta.antigravity` is `{}`, and answers the
  prompt `end_turn` with a usage
- **WHEN** a step runs
- **THEN** the step fails with `the Antigravity CLI reported a usage update without its turn usage.`

#### Scenario: A turn on the Antigravity engine is answered with its usage as before
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner asks Duq to list the connected servers
- **THEN** the owner is answered with the list, and the journal's `model.replied` of the turn holds `input_tokens`
  and `cache_read_input_tokens` above zero

### Requirement: The service engine runs one step at a time

The service `engine` SHALL give its engine a step only after the step before it has ended, also when the core has
cancelled that step and no longer waits for it. A step whose call ends while it waits SHALL NOT be given to the engine.

#### Scenario: Pipeline: A step waits for the end of a cancelled one
- **GIVEN** a served engine whose cancelled step takes time to end
- **WHEN** the core cancels a step and begins the next one
- **THEN** the engine is given the next step only once the cancelled one has ended, and the next step's reply arrives

### Requirement: The core calls the runtime through the engine service
A model call of an engine with a runtime SHALL be served by the service `engine` with the contract of a step
(`engine-native`): the last message the model reports always arrives, after those sent before it; the reply
carries the usage of its last model call; a failure reaches the caller as an error of the same text and no kind;
a cancelled call is cancelled in the runtime.

#### Scenario: Pipeline: A step through the service keeps the engine's contract
- **GIVEN** a client of the engine service joined by `bufconn` to a server of the engine in memory
- **WHEN** `enginetest.Contract` runs on the client, and a step of an engine that reports two messages runs with a
  watcher
- **THEN** every case of the suite passes, and the watcher receives the second message last

#### Scenario: Pipeline: A failure of the served engine keeps its text
- **GIVEN** an engine served over gRPC whose step fails with each sentence the engine port names, and with an error
  of another text
- **WHEN** a step is called through the client
- **THEN** each error has the text of the served engine's error

#### Scenario: Pipeline: A cancelled step is cancelled in the served engine
- **GIVEN** an engine served over gRPC whose step waits for its context
- **WHEN** the caller cancels the step
- **THEN** the served engine's context is cancelled and the caller's step returns the cancellation

### Requirement: The service EngineService of the package duq.engine.v2
`proto/duq/engine/v2/engine.proto` SHALL declare `EngineService` with `Run` (a stream of `RunRequest` — `RunStart`, `ToolResult`, or joining `Message` — to `RunResponse` — watched `Message`, `ToolCall`, `Reply`, or text-only `Failure`, delivering joining messages in order while accepting tool results) and `GetQuota` (`GetQuotaRequest` to `GetQuotaResponse` carrying `supported` and `QuotaGroup` buckets).

#### Scenario: Pipeline: A provider that lists no tool offers none to the served engine
- **GIVEN** an engine served over gRPC, and a request whose provider lists no tool
- **WHEN** a step is called through the client
- **THEN** the served engine's request has no provider

#### Scenario: Pipeline: A message and a tool's result cross the service together
- **GIVEN** an engine served over gRPC whose step calls a tool
- **WHEN** messages arrive while the tool runs, and the engine takes them after the tool's result
- **THEN** the engine is given the result and every message whole and in order, and the client's reply says how many the
  model read

### Requirement: The package duq.engine.v1 is retired
The messages of `duq.engine.v1` SHALL be changed in no place: the service that drops `offers_tools`, `FailureKind`
and the kind of a `Failure` is the new package `duq.engine.v2`, and `proto/duq/engine/v1/engine.proto` is deleted
and named among the retired files of `proto/buf.yaml`, as the retired files of the node's link are. The breaking
rules `FILE` SHALL stay whole for every file that remains.

#### Scenario: Pipeline: The retired package of the engine service passes the message contract
- **WHEN** the pipeline runs `buf lint` and `buf breaking` of `proto/` against the base of the change
- **THEN** both pass with the rules `FILE` whole for every file that remains, and `internal/gen` holds
  `duq/engine/v2` and no `duq/engine/v1`

### Requirement: A message of the engine service is bounded by gRPC's default
Neither end of the engine service SHALL set a bound of a message's size: a message of `Run`, the request with its
whole context or a tool's result among them, is bounded by gRPC's default of 4 MiB received. A step with a larger
message SHALL fail with gRPC's own error, which names the message's size and the bound. No variable sets another
bound.

#### Scenario: Pipeline: A tool result above gRPC's bound fails the step by name
- **GIVEN** an engine served over gRPC whose step calls a tool, and a provider that answers it with 5 MiB of text
- **WHEN** the step runs through the client
- **THEN** it fails with an error whose text holds `larger than max` and `4194304`

### Requirement: The Antigravity runtime's environment is three variables
The Antigravity adapter SHALL start its runtime, for a step, for its sign-in and for its status, with exactly
`HOME` (the engine's directory), `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` and `AGY_CLI_AUTO_COMPACT_OVERRIDE=100%`, in
the engine's directory, and with no variable of its own process.

#### Scenario: The running Antigravity runtime holds three variables
- **GIVEN** the production installation with the engine `antigravity`, signed in
- **WHEN** the owner sends `hello` and, during the turn, the environment of the process `agy` in the service `engine`
  is read from `/proc`
- **THEN** it holds exactly the three variables, and the owner is answered

### Requirement: The Antigravity engine drops the text written before a tool call
The runtime asks permission for every tool call (`toolPermission: strict`). On a permission request of the running
prompt the adapter SHALL drop the text collected so far, so that the reply and the reports after it hold the text
of the prompt's last model call alone (`engine-native`).

#### Scenario: Pipeline: The Antigravity engine does not join the text around a tool call
- **GIVEN** a prompt of the adapter that offers `read_note`, with a watcher
- **WHEN** the runtime sends the message chunk `Let me look.`, asks permission for a call of `read_note`, calls it,
  and sends the message chunk `Done.`
- **THEN** the reply's text is `Done.`, and the last report holds the text `Done.`

### Requirement: The Antigravity engine reports the usage of the prompt's last model call
The runtime answers a prompt with the token counts of its model calls added together, and after each call sends the
counts so far in `_meta.antigravity.turnUsage` of a usage update. The adapter SHALL report as the usage of a step the
counts of the last answer less those of the usage update before the last one, each read as `prompt-cache` reads them. An
update that equals the usage of a replaced prompt's answer SHALL be deducted from nothing: the counts then begin anew.

#### Scenario: Pipeline: The Antigravity engine reports its last model call and not the prompt's sum
- **GIVEN** a prompt of the adapter in which the runtime's model calls the offered tool `connectors_list` and then
  answers
- **WHEN** the runtime sends a usage update of the usage
  `{"inputTokens":2449,"outputTokens":66,"cachedReadTokens":46942}` after the first model call and one of
  `{"inputTokens":4665,"outputTokens":191,"cachedReadTokens":94284}` after the second, and answers the prompt with
  the second, as the recording `tool` holds them
- **THEN** the reply's usage is 49558 input tokens, 125 output tokens and 47342 input tokens read from the cache

#### Scenario: Pipeline: The counts that begin anew after a replaced prompt are the last model call's
- **GIVEN** the recording `joined-tool`, in which the replaced prompt is answered with the usage of the first model call
- **WHEN** a step runs on it and is given the message
- **THEN** the usage of the reply is the whole usage of the last prompt's answer

### Requirement: The tests of the Antigravity adapter replay recordings of the runtime
The files `internal/engine/antigravity/testdata/<case>.jsonl` SHALL hold what the adapter and the Antigravity CLI
wrote to each other on production: a first line naming the runtime's version, then each message in order, its
direction marked, with no address, account, token or path of the machine. A test of the adapter whose stream a
recording holds SHALL answer the adapter with the recording and with no stream written by hand.

#### Scenario: Pipeline: A recorded answer of the Antigravity runtime is the reply
- **GIVEN** the recordings `answer`, of a prompt in a new session, and `load`, of a prompt in a session a new process
  of the runtime loads
- **WHEN** a step runs on each, without a session and in the session `a475c888-121f-4d1b-aa70-515a235c0ef1`
- **THEN** the replies are `ready` in the session `d65dcf9f-fb00-4872-ad00-f3e7d6359d40` and `Paris` in the session of
  the step, and the adapter prompted the first with the history and the last message and the second with the last
  message alone

#### Scenario: Pipeline: A recorded session the runtime lost is built from the context
- **GIVEN** the recording `lost`, in which the runtime answers `session/load` with the error -32002
  `Session not found: d65dcf9f-fb00-4872-ad00-f3e7d6359d40`
- **WHEN** a step runs in the session `d65dcf9f-fb00-4872-ad00-f3e7d6359d40`
- **THEN** the adapter opens a new session and prompts it with the history and the last message, and the reply is
  the thought and the text `again` in the session `56cfe48e-2f36-4751-bca1-9dbe8121751a`

#### Scenario: Pipeline: A recorded tool call of the Antigravity runtime is allowed and counted apart from the call after it
- **GIVEN** the recording `tool`, in which the runtime asks permission for `mcp_duq_connectors_list`, calls
  `connectors_list` through the bridge with the arguments `{}`, and reports the usage
  `{"inputTokens":2449,"outputTokens":66,"cachedReadTokens":46942}` after the first model call and
  `{"inputTokens":4665,"outputTokens":191,"cachedReadTokens":94284}` after the second and in its answer
- **WHEN** a step that offers `connectors_list` runs
- **THEN** the adapter answers the permission request with the option `allow`, the provider is called once, and the
  reply holds the call, its response and the text after it, with 49558 input tokens, 125 output tokens and 47342
  input tokens read from the cache

#### Scenario: Pipeline: A recorded tool call that waits for the owner is answered, and so is the prompt after the approval
- **GIVEN** the recording `card`, of a prompt in which the runtime calls `tool_call` for a tool of a connected server,
  and of the next prompt of the same session
- **WHEN** two steps run in that session
- **THEN** the first reply holds the tool call and the text after it, the second the answer alone, the provider is
  called once with the recorded arguments, and each prompt holds the last message alone

### Requirement: The Antigravity engine sends the messages of a running step as later prompts
The adapter SHALL send each message of `Request.Joining` as one more `session/prompt`, one at a time, once the runtime works on the open prompt. The answer of a replaced prompt SHALL end nothing, whatever its stop reason or usage; that of the last prompt SHALL end the step. A later prompt that fails without replacing the open prompt SHALL NOT be counted, and no more SHALL be sent in the step. A runtime before 1.5.31, or naming no version, SHALL be sent none.

#### Scenario: Pipeline: A runtime that takes no later prompt is sent none
- **GIVEN** a runtime that names the version `1.5.30`
- **WHEN** a message arrives during a step
- **THEN** the runtime is sent one prompt, and `Joined` is 0

#### Scenario: Pipeline: A recorded prompt sent during a tool is answered once
- **GIVEN** the recording `joined-tool`, in which the runtime answers the first prompt at once when a second one comes during
  a tool, and the second when the work ends
- **WHEN** a step runs on it and is given the message
- **THEN** the reply is the one answer of the last prompt, and `Joined` is 1

#### Scenario: Pipeline: A recorded prompt sent during an answer continues it
- **GIVEN** the recording `joined-answer`, in which the first prompt is answered without usage and the model, its answer
  written, writes a second one that begins with two line breaks
- **WHEN** a step runs on it and is given the message
- **THEN** the reply holds both answers with one empty line between them and the usage of the last model call

#### Scenario: Pipeline: A recorded prompt the runtime refuses leaves the step to the first
- **GIVEN** the recording `joined-refused`, in which a prompt sent while a permission request is open fails with -32603
- **WHEN** a step runs on it and is given the message
- **THEN** the step is answered by the first prompt, and `Joined` is 0

#### Scenario: Pipeline: A later prompt refused after the open prompt answered leaves the step to the open one
- **GIVEN** a running prompt that completes its turn and returns its answer before a sent later prompt's refusal error arrives
- **WHEN** the step finishes with another message still waiting in `Request.Joining`
- **THEN** the step returns the completed open prompt's answer and usage with `Joined` equal to 0, and sends no third prompt

### Requirement: EngineService carries the target model level

`duq.engine.v2.RunStart` SHALL include `string level = 6;` (`""` treated as `"default"`). `duq engine` SHALL construct one engine instance per level (`default`, `cheap`, `strong`) of `DUQ_ENGINE` using its single credential and serve all three through `remote.NewLevelsServer`.

#### Scenario: Pipeline: Remote engine client routes calls by level
- **GIVEN** `remote.NewLevelClient(conn, models.Cheap)` connected over `bufconn` to `remote.NewLevelsServer`
- **WHEN** `Step` is called
- **THEN** `RunStart.level` is `"cheap"` and the `cheap` engine instance handles the request

### Requirement: Antigravity adapter queries subscription quota
`internal/engine/antigravity.Adapter` SHALL expose `Quota` executing `<runtime> usage --json` with the adapter's three-variable environment (`HOME`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`, `AGY_CLI_AUTO_COMPACT_OVERRIDE=100%`), parsing quota groups and buckets (`id`, `name`, `description`, `window`, clamped `remaining_fraction`, `reset_time`), and `remote.Server` SHALL serve it over `EngineService.GetQuota`.

#### Scenario: Pipeline: Antigravity adapter parses subscription quota and forwards it over EngineService
- **GIVEN** a mock `agy` executable answering `usage --json` with `Gemini Models` (`5h` and `weekly` buckets) and `remote.NewLevelPoolsServer` configured with `remote.WithQuota`
- **WHEN** `antigravity.Quota` runs and `remote.Client.Quota` queries `EngineService.GetQuota` over `bufconn` (both with and without `WithQuota`)
- **THEN** `antigravity.Quota` runs `usage --json` with the exact three environment variables, parses the groups and clamped fractions, `Client.Quota` returns `supported: true` with the mapped groups when configured, and returns `supported: false` when unconfigured
