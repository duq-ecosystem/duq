## REMOVED Requirements

### Requirement: The core calls the runtime through the engine port
**Reason**: Its scenario `Pipeline: A named failure of the engine keeps its name` pins a kind of failure carried
beside its text over gRPC, which nothing in the core reads: the application shows the owner the text and asks for no
name.
**Migration**: `The core calls the runtime through the engine service`.

### Requirement: The service EngineService
**Reason**: It declares `offers_tools` and `FailureKind`, and its scenario `Pipeline: A step that offers an empty
list of tools still offers tools` pins a difference no adapter makes: a provider that is nil and one that lists no
tool are served the same.
**Migration**: `The service EngineService of the package duq.engine.v2`.

### Requirement: The Antigravity runtime is started with three variables
**Reason**: Its scenario `Pipeline: The runtime's command holds three variables` is held by a test that compares the
command's environment with a copy of the same list, which shows nothing.
**Migration**: `The Antigravity runtime's environment is three variables`, verified on the running process.

## ADDED Requirements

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
`proto/duq/engine/v2/engine.proto` SHALL declare the service `EngineService` with its one RPC `Run`, a stream of
`RunRequest` to a stream of `RunResponse`. `RunRequest` SHALL be one of `RunStart` (system, summary, messages,
session, tools) and `ToolResult`; `RunResponse` one of the watched `Message`, `ToolCall`, `Reply` and `Failure`,
which holds its text alone. One `Run` SHALL be one step.

#### Scenario: Pipeline: A provider that lists no tool offers none to the served engine
- **GIVEN** an engine served over gRPC, and a request whose provider lists no tool
- **WHEN** a step is called through the client
- **THEN** the served engine's request has no provider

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
The runtime answers a prompt with the token counts of all its model calls added together, and after each model
call it sends a usage update whose `_meta.antigravity.turnUsage` holds the counts so far. The adapter SHALL report
as the usage of a step the counts of the prompt's answer less those of the usage update before the prompt's last
one, each read as `prompt-cache` reads them, and SHALL NOT report the answer's counts for a prompt of several model
calls.

#### Scenario: Pipeline: The Antigravity engine reports its last model call and not the prompt's sum
- **GIVEN** a prompt of the adapter in which the runtime's model calls the offered tool `connectors_list` and then
  answers
- **WHEN** the runtime sends a usage update of the usage
  `{"inputTokens":2449,"outputTokens":66,"cachedReadTokens":46942}` after the first model call and one of
  `{"inputTokens":4665,"outputTokens":191,"cachedReadTokens":94284}` after the second, and answers the prompt with
  the second, as the recording `tool` holds them
- **THEN** the reply's usage is 49558 input tokens, 125 output tokens and 47342 input tokens read from the cache

## MODIFIED Requirements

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

### Requirement: The Antigravity engine runs the Antigravity CLI
The adapter `antigravity` SHALL keep one process `<runtime> acp --cli_dir_name=duq --agent duq
--include-default-customizations=false` between steps, spoken to in the Agent Client Protocol, and SHALL start
another when the system text, the bridge's address or the offered tools differ. Before a start it SHALL write the
agent file `duq`, with the system text, no built-in tool and no MCP server, and the settings
`{"toolPermission":"strict"}`.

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

### Requirement: The package internal/engine/antigravity is the adapter of the Antigravity CLI
`internal/engine/antigravity` SHALL hold the adapter `antigravity`: the runtime's command, its agent and settings
files, the ACP client with its permission answers, and the sign-in by the CLI's own commands. It SHALL import the
standard library, `github.com/coder/acp-go-sdk`, `internal/engine`, `adapter`, `step`, `process`, `mcpbridge`,
`transcript`, `internal/dialog`, `internal/tools` and `internal/atomicfile`. Only the registry SHALL import it.

#### Scenario: Pipeline: The ACP library is used by the Antigravity adapter only
- **WHEN** a file outside `internal/engine/antigravity` imports `github.com/coder/acp-go-sdk`
- **THEN** the linter fails the pipeline
