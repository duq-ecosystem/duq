## REMOVED Requirements

### Requirement: A vendor's runtime runs in its own container
**Reason**: Its scenario `Pipeline: Without a runtime the stack has no service engine` demands a test that reads the
text of `deploy/compose.yaml`, which shows nothing of the running stack and which the project forbids.
**Migration**: The requirement `A vendor's runtime runs in a container of its own` holds the same behaviour with the
scenarios that show it.

### Requirement: The runtime's container holds nothing of Duq
**Reason**: It names a bus and NATS, which the stack does not have, and its pipeline scenario reads the text of
`deploy/compose.yaml`.
**Migration**: The requirement `The runtime's container is given nothing of Duq` states what the stack has.

### Requirement: The Antigravity runtime is given a clean environment
**Reason**: Its production scenario shows only that the owner is answered, not what the runtime's environment holds.
**Migration**: The requirement `The Antigravity runtime is started with three variables` holds the same rule with a
scenario that reads the environment.

## ADDED Requirements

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

### Requirement: The Antigravity runtime is started with three variables
The Antigravity adapter SHALL start its runtime, for a step, for its sign-in and for its status, with exactly
`HOME` (the engine's directory), `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` and `AGY_CLI_AUTO_COMPACT_OVERRIDE=100%`, in
the engine's directory, and with no variable of its own process.

#### Scenario: The running Antigravity runtime holds three variables
- **GIVEN** the production installation with the engine `antigravity`, signed in
- **WHEN** the owner sends `hello` and, during the turn, the environment of the process `agy` in the service `engine`
  is read from `/proc`
- **THEN** it holds exactly the three variables, and the owner is answered

#### Scenario: Pipeline: The runtime's command holds three variables
- **GIVEN** a process whose environment holds `DUQ_POSTGRES_DSN`
- **WHEN** the Antigravity adapter builds the command of its runtime
- **THEN** the command's environment holds exactly the three variables

### Requirement: The Antigravity engine runs the Antigravity CLI
The adapter `antigravity` SHALL keep one process `<runtime> acp --cli_dir_name=duq --agent duq
--include-default-customizations=false` between steps, spoken to in the Agent Client Protocol, and SHALL start
another when the system text, the bridge's address or the offered tools differ. Before a start it SHALL write the
agent file `duq`, with no built-in tool and no MCP server but Duq's, and the settings `{"toolPermission":"strict"}`.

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
its `Authorization` header when the step offers tools, and no MCP server otherwise: the runtime does not read the
server from the agent file alone.

#### Scenario: Pipeline: A session request names Duq's MCP server only when tools are offered
- **GIVEN** a step that offers `read_note` in a named session, a step that offers it in a new session, and a step
  that offers no tool
- **WHEN** the adapter opens the session of each
- **THEN** the first two requests name the server `duq` at the bridge's address with the `Authorization` header of
  the agent file, and the third names none

### Requirement: The Antigravity engine allows only the tools Duq offers
The adapter SHALL answer a permission request `allow once` only for a call of a tool the step offers, and
`reject once` for every other. A call is of an offered tool when it is `call_mcp_tool` whose input names the server
`duq` and the tool, or its name is the tool's behind `mcp__duq__`, `mcp_duq_` or `duq/`. A step that ends without
text after a rejection SHALL fail with `engine.ErrToolRejected`.

#### Scenario: Pipeline: A built-in tool of the runtime is rejected
- **GIVEN** a prompt of the adapter that offers the tool `read_note`
- **WHEN** the runtime asks permission for `call_mcp_tool` of the server `duq` and the tool `read_note`, and for
  its own tool `run_command`
- **THEN** the first is answered with the option of the kind `allow_once` and the second with `reject_once`

#### Scenario: Pipeline: A tool of Duq named behind the server's prefix is allowed when offered
- **GIVEN** a prompt of the adapter that offers the tool `read_note`
- **WHEN** the runtime asks permission for `mcp__duq__read_note`, `mcp_duq_read_note` or `duq/read_note`, and for
  `mcp__duq__delete_note`, `mcp_duq_delete_note` or `duq/delete_note`
- **THEN** each of the first three is allowed and the step succeeds with the call of `read_note`, and each of the
  last three is rejected and the step fails with `engine.ErrToolRejected`

#### Scenario: Owner lists the connectors on the Antigravity engine
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner asks Duq in Telegram to list the connected servers
- **THEN** Duq answers with the list of `connectors_list`, not `Turn failed: the model tried to use a tool Duq did
  not offer.`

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
A session request the runtime answers with the code -32000 SHALL fail the step with the signed-out error and stop
the runtime. A prompt that ends without usage SHALL fail with `the Antigravity CLI failed: <the last message chunk>`.
An error of the connection after the runtime exited SHALL be `the engine exited: <status>`; any other answer of the
runtime SHALL be its message with its data.

#### Scenario: A signed-out Antigravity runtime is told to the owner
- **GIVEN** a running core with the engine `antigravity` whose runtime's sign-in was removed
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`

#### Scenario: Pipeline: A prompt without usage fails with the runtime's last words
- **GIVEN** a call of the adapter that received the message chunk `quota exceeded`
- **WHEN** the runtime ends the prompt without usage
- **THEN** the answer of the call is the error `the Antigravity CLI failed: quota exceeded`

### Requirement: engine-isolation is built of these packages
The capability SHALL be built of `internal/engine/remote` (the engine port over gRPC), `internal/credentials/file`
(a runtime's sign-in in a file), `internal/engine/antigravity` (the adapter of the Antigravity CLI),
`proto/duq/engine/v1` with its generated `internal/gen/duq/engine/v1`, and the commands `duq engine` and `duq engine
healthcheck` of `cmd/duq`, each package with one strict depguard rule.

#### Scenario: Pipeline: The linter holds the import rules of engine-isolation
- **WHEN** the pipeline runs `golangci-lint run`
- **THEN** it passes, and an import added to one of these packages that its rule does not allow fails it

### Requirement: The package internal/engine/remote carries the engine port over gRPC
`internal/engine/remote` SHALL hold `Client`, an `engine.Engine` over a connection, and `Server`, which serves an
`engine.Engine`, and the conversion of the port's values to and from the messages of `proto/duq/engine/v1`. It SHALL
import the standard library, `google.golang.org/grpc`, `internal/gen/duq/engine/v1`, `internal/engine`,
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
standard library, `github.com/coder/acp-go-sdk`, `internal/engine`, `adapter`, `process`, `mcpbridge`, `transcript`,
`internal/dialog`, `internal/tools` and `internal/atomicfile`. Only the registry SHALL import it.

#### Scenario: Pipeline: The ACP library is used by the Antigravity adapter only
- **WHEN** a file outside `internal/engine/antigravity` imports `github.com/coder/acp-go-sdk`
- **THEN** the linter fails the pipeline

### Requirement: The service EngineService
`proto/duq/engine/v1/engine.proto` SHALL declare the service `EngineService` with its one RPC `Run`, which takes a
stream of `RunRequest` and returns a stream of `RunResponse`. `RunRequest` SHALL be one of `RunStart` (system,
summary, messages, session, tools, `offers_tools`)
and `ToolResult`; `RunResponse` one of the watched `Message`, `ToolCall`, `Reply` and `Failure` (`FailureKind`,
text). One `Run` SHALL be one step.

#### Scenario: Pipeline: A step that offers an empty list of tools still offers tools
- **GIVEN** an engine served over gRPC, and a request whose provider lists no tool
- **WHEN** a step is called through the client
- **THEN** the served engine's request has a provider, and it lists no tool

### Requirement: The client and the server of the remote engine
The client `remote.NewClient` builds over a gRPC connection SHALL be an `engine.Engine` whose `Step` fails with
`engine.ErrUnreachable` when gRPC finds the call `Unavailable` and whose `Close` does nothing. The server of
`remote.NewServer` SHALL serve `Run` from the engine it is given. A `Failure` SHALL carry the kind of the port's named error and
its text; a tool result no call waits for SHALL end the stream with `InvalidArgument`.

#### Scenario: Pipeline: A tool result nobody waits for ends the step
- **GIVEN** an engine served over gRPC whose step waits for a tool call's result
- **WHEN** the stream brings a tool result with an identifier no call has
- **THEN** the step ends with an error, and the tool call returns it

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

### Requirement: The libraries of engine-isolation
The capability SHALL use `google.golang.org/grpc` with its health service and `google.golang.org/protobuf`, the
code of `internal/gen` generated by Buf, and `github.com/coder/acp-go-sdk` for the Agent Client Protocol. Written by
hand SHALL be only the conversion between the port's values and the proto messages and the matching of a tool call
to its result on the stream of `Run`, which gRPC does not give for calls that run the other way.

#### Scenario: Pipeline: Tool calls of one step that run at once get their own results
- **GIVEN** an engine served over gRPC whose step calls two tools at the same time
- **WHEN** the step runs through the client, whose provider answers each call with its tool's name
- **THEN** each call of the served step returns the result of its own tool

### Requirement: The remote client runs a step's tool calls one after the other
The client SHALL run a step's tool calls on the caller's provider one after the other, in the order they arrive:
the agent's gate records its approvals in that order and takes no calls at once.

#### Scenario: Pipeline: The caller's provider is given one tool call at a time
- **GIVEN** an engine served over gRPC whose step calls two tools at the same time
- **WHEN** the step runs through the client
- **THEN** the caller's provider runs the second call only after the first has returned
