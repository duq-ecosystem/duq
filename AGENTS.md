# AGENTS.md

## Project overview

Duq is a self-hosted personal AI assistant. The user talks to it in Telegram; it remembers, uses tools, and acts on
the user's devices. Any developer can deploy it on their own server. Licensed under Apache-2.0.

Development is spec-driven: every capability is specified as an OpenSpec change before any code is written.

## Repository structure

| Path | Contents | Read when |
|---|---|---|
| `docs/architecture.md` | Processes, connections, architecture rules `A-*`, open questions `Q-*` | Before any design or code decision |
| `docs/capabilities.md` | Capability map with IDs, order, and status | To find a capability or its ID |
| `docs/images/first-greeting-0.0.0.0.png` | The picture in `README.md`: the first message Duq sent, on version 0.0.0.0, a keepsake, never replaced | Changing what `README.md` shows |
| `openspec/specs/<capability>/spec.md` | Current requirements of a capability | Before touching that capability |
| `openspec/changes/<change>/` | A change in progress: `proposal.md`, spec delta, `tasks.md`, optional `design.md` | While working on that change |
| `openspec/config.yaml` | The OpenSpec schema and the context every artifact is written in | Changing how changes are written |
| `.agents/skills/`, `.claude/skills/` | The OpenSpec skills `openspec-*`, generated and not tracked | To run a workflow step |
| `CONTRIBUTING.md` | How an outside person reports a problem and proposes a change | Changing the workflow or a boundary below |
| `SECURITY.md` | Supported versions and how to report a vulnerability privately | Changing how releases are published |
| `CODE_OF_CONDUCT.md` | The conduct expected in the project's spaces and how to report a breach | Changing how conduct is reported |
| `.github/ISSUE_TEMPLATE/`, `.github/PULL_REQUEST_TEMPLATE.md` | The forms of a bug report and a capability proposal, the links for a question and a vulnerability, the checklist of a pull request | Changing what a reporter or a contributor is asked |
| `scripts/install.sh` | The install command of `README.md`: checks root and Docker, takes `duq` out of the image, runs `duq install` | Changing how a machine is set up |
| `deploy/compose.yaml` | The stack: Postgres, the core with its HTTP port, its node port and its public port `DUQ_PUBLIC_PORT` on `127.0.0.1`, given the name of the server's node; in the profile `runtime`, the service `engine` that runs a vendor's runtime on a network of its own with the core; in the profile `edge`, the service `edge`, Caddy, on the ports 80 and 443, which obtains the certificate of `DUQ_PUBLIC_HOST` and forwards to the core's public port; their volumes and health checks; every service with no capability and no new privilege but the capabilities it names | Changing a service of the stack |
| `deploy/.env.example` | Every variable of the configuration, with a placeholder and its rules; the installer asks from it | Adding or changing a variable |
| `deploy/embed.go` | The package `deploy`: `compose.yaml` and `.env.example` embedded, for the installer | Changing what an installation holds |
| `Dockerfile` | The image of the core and the node | Changing how the programs are packaged |
| `.github/workflows/ci.yaml` | The pipeline of every push: the checks, the image, the deployment of `master`; the job `release`, which releases the version of a green push to `master` that has no tag yet | Changing a check, the deployment or how a version is released |
| `.github/workflows/environment.yaml` | The workflow of a branch: at every push, copies a new upstream image into the project's registry, and builds the CI environment image from the branch's files and pushes it under the tag of its inputs in place of the earlier one | Changing how the pipeline's environment is built, or the version of an upstream image |
| `.golangci.yaml` | The linter configuration: formatting, the forbidden calls, the import rules of `A-3`, the bounds on code size | Changing a linter rule or an import rule |
| `proto/buf.yaml`, `proto/buf.gen.yaml` | The Buf lint and breaking rules of `proto/`, and the generation of `internal/gen` | Retiring a message or changing code generation |
| `cmd/duq` | The core and its composition root: `duq` (run), `duq healthcheck`, `duq login`, `duq pair`, `duq credential`, `duq node` (the hash of a node's key into the store of secrets), `duq engine` (the service of a vendor's runtime) and `duq engine healthcheck`, `duq install`, `duq switch` (the engine of the installation the program lies in) and `duq deploy`; configuration, the HTTP server with the handlers of `internal/api`, the node listener that serves the link of the nodes; the public listener at `DUQ_PUBLIC_ADDR` with the routes of `api.Public`; the discovery of tools with its limits `DUQ_TOOLS_SEARCH_LIMIT` and `DUQ_TOOLS_LISTING_LIMIT`, given to the agent as the wrapping of a turn's tools; the connectors' manager given the client of the servers and the client of the registry, built from `DUQ_MCP_REGISTRY_URL`, `DUQ_CONNECTORS_SEARCH_LIMIT`, `DUQ_CONNECTORS_TIMEOUT` and the bounds `DUQ_CONNECTORS_TOOLS_LIMIT`, `DUQ_CONNECTORS_TEXT_LIMIT`, `DUQ_CONNECTORS_RESULT_LIMIT`, `DUQ_CONNECTORS_BODY_LIMIT`, reaching the servers and the registry by a transport whose dialer refuses an address that is not public (`outside.go`), its provider behind the approval gate and its `Commands`, with the engine command, given to the agent; its sign-ins built from `DUQ_PUBLIC_URL` and `DUQ_CONNECTORS_SIGNIN_TIMEOUT`, which tell the owner through the agent; the channel built with its credential, kept in the store of secrets (`credential.go`); the engine in the core's process, or, for an engine with a runtime, the engine port at `DUQ_ENGINE_ADDR` (`engine.go`); where an engine's sign-in is kept, decided in one place, `RuntimeConfig.credentials` (`login.go`): nowhere, the file of the engine's directory (`internal/credentials/file`) for an adapter with a runtime, the store of secrets (`internal/credentials/store`) otherwise; the flags and the screen of `duq pair`, whose pairing is `internal/pairing`; `main` calls one function that takes the revision, the arguments, the environment, the streams and what the core opens outside its process (`outside.go`), and returns the exit status | Working on the core |
| `cmd/duq-node` | The node and its composition root: `duq-node` (run) and `duq-node install`; configuration, the stream to the core opened with the node's key and opened again after a pause of gRPC's default backoff, information responder, the switch of the engine at the core's request by `duq switch` of the node's own directory (`switch.go`), readiness notification, installer; `main` calls one function that takes the revision, the arguments, the environment, the streams and the options of the connection to the core, and returns the exit status | Working on the node |
| `internal/version` | The build revision of the programs, set by the linker; the file `VERSION`, the one place of the version, read by `Version()`, and `notes/<version>.md`, what each version brought told to a user; both embedded into the programs | Releasing a version: only `VERSION` and its notes are edited |
| `internal/dialog` | The values of a conversation: messages, their parts and roles, the message of one text part (`TextMessage`), whether a message holds a tool part (`HasToolParts`), the usage of a call with its count of input tokens read from a prompt cache | Changing the form of a message |
| `internal/engine` | The engine port (`A-11`): what a model call takes and returns, how an adapter is configured, set up and signed in (on the runtime's own screen on the owner's terminal, or through Duq's question), whether it starts a vendor's runtime (`Runtime`), where its sign-in is kept, the `PATH` a runtime is started with (`Config.Path`), the errors every adapter names (`ErrToolRejected`, the text of a tool Duq did not offer; `ErrClosed`, of a closed engine) and the eight a call ends with (`Errors`), each carried over gRPC as its own kind; the model's message of a step, its reasoning, the step's tool parts and its text, in this order for every adapter (`Message`); the block of a conversation's summary (`Summary`); interfaces, values and their constructors only | Changing what every engine adapter offers |
| `internal/engine/process` | What the engine adapters share: a step bounded by its timeout that stops what it left running (`Timed`); a started runtime (`Process`) built of its streams and its kill and wait (`New`, which the unit tests use) or of a command, with its standard error logged (`Start`), that logs `engine exited` for an exit nobody asked for, gives the error of its wait (`Err`) and is killed (`Kill`, `Stop`) or closed without a kill (`Close`); imported only by `internal/engine/native`, `internal/engine/claude` and `internal/engine/antigravity` | Changing how an adapter starts, bounds or stops its runtime |
| `internal/engine/antigravity` | The Antigravity CLI adapter: one kept `agy acp` process (`process.Process`) spoken to in ACP, its settings and agent files written by `atomicfile.Write`; `signin.go` runs `agy login --no-browser` on the owner's terminal and reads nothing of it | Changing how the core talks to the Antigravity CLI |
| `internal/engine/claude` | The Claude Code CLI adapter: one kept `claude -p` process (`process.Process`) spoken to in stream-json, started with the `PATH` of its configuration, its MCP configuration written by `atomicfile.Write`; the subscription token of `claude setup-token` as its sign-in, kept in the file `credential` of the engine's directory; `signin.go` runs it on the owner's terminal and is the one place that reads the CLI's screen, for the token only, a workaround | Changing how the core talks to the Claude Code CLI |
| `internal/engine/mcpbridge` | Loopback HTTP MCP bridge built on `github.com/modelcontextprotocol/go-sdk` that offers a step's gated tools to subscription runtimes inside `P-5` by one function (`Offer`), with the whole value of the `Authorization` header a runtime presents, created with the adapter, and records tool-call/response parts; keeps the first error the provider returned during a step with that step, which the adapter takes with the step's parts in one take (`Taken`) and returns from the step, and logs the error of a tool whose step ended before it; `ToolPrefix`, the prefix a runtime gives the name of each of Duq's tools; imported only by `internal/engine/claude` and `internal/engine/antigravity` | Changing how runtime adapters expose Duq's tools over MCP |
| `internal/engine/transcript` | The text of a conversation's history (`Prompt`) that an adapter of a vendor's CLI gives its runtime; imported only by `internal/engine/claude` and `internal/engine/antigravity` | Changing what a CLI runtime is given of the context |
| `internal/engine/native` | The native engine adapter: one chat completion call per step to the model provider; the provider's requests and responses and the conversion of a conversation into them (`wire.go`); the reading of its stream (`stream.go`); the API key as its sign-in (`signin.go`) | Changing how the core talks to a model provider |
| `internal/engine/registry` | The engine adapters by name | Adding an engine adapter |
| `internal/engine/remote` | The engine port over gRPC (`EngineService` of `proto/duq/engine/v1`, its one RPC `Run`): the client the core calls and the server `duq engine` serves; imports no adapter | Changing how the core reaches a vendor's runtime |
| `internal/atomicfile` | The replacement of a file whole (`Write`): a temporary file beside it, given its mode and renamed over it, removed on a failure | Changing how Duq replaces a file |
| `internal/credentials/file` | The sign-in of an engine with a runtime in the file `credential` of the engine's directory, mode 0600; imported only by `cmd/duq` | Changing where a runtime's sign-in is kept |
| `internal/credentials/store` | The sign-in of an engine without a runtime as the row `engine/<adapter>` of the store of secrets; imported only by `cmd/duq` | Changing where an engine's key is kept |
| `internal/environment` | The reader of a configuration struct from the variables a lookup returns; the one place that reads `env` tags, and that refuses a field tagged `positive:"true"` that is not above zero | Changing how a program reads its variables |
| `internal/models` | The table of models (`A-22`), `models.json`: the model of every engine adapter for the levels (`Level`) `default`, `cheap` and `strong`, the only place that names a model; its reader, and its check against the registered adapters | Changing a model or adding an engine adapter |
| `internal/channel` | The channel port: a place people talk to Duq in, what arrives from it with its sender, command name, and optional approval button press (`Inbound.Approval`), the draft of an answer while it is written, confirmation cards and resolution (`Approvals`), messages with choice buttons and a press on one (`Choices`, `Inbound.Choice`), the link and wait of a pairing code, and what an adapter declares to the installer (its menu line, its credential question, its texts) | Changing what every channel adapter offers |
| `internal/channel/registry` | The channel adapters by name; the only importer of a channel adapter | Adding a channel adapter |
| `internal/channel/telegram` | The Telegram adapter: its variables, polling (`message` and `callback_query`) with a wait of `DUQ_TELEGRAM_POLL_GRACE` beyond the long poll (`Config.PollGrace`), sending with `sendRichMessage` a text as the Markdown of a rich message, which Telegram renders, cut as text at the limit of a rich message with a fenced code block closed and opened again across a cut (`cut.go`), the drafts of an answer as Markdown under Telegram's thinking element and Telegram's limit of them, approval cards built as blocks, so nothing of them is parsed, with inline buttons and clearing buttons on resolution, and texts with one row of choice buttons whose callback data is `ch:<identifier>` (`choice.go`), each sent as an answer is, by one send of rich messages with the buttons under the last, the name of a command read from Telegram's `bot_command` entity at offset 0, the start link of a pairing code; its token question and texts for the installer | Changing how the core talks to Telegram |
| `internal/command` | The command port: a command of the core (`Command`, its name and its run), a call with its identifier, its words and its reply, and the reply with its choices and its plain line | Changing what every command of the core offers |
| `internal/command/enginecommand` | The command of the core `/engine`: the engine the core runs on with a choice for every other, and the switch through the server's node | Changing how the owner switches the engine |
| `internal/identity` | The identity port (`A-23`): users, their accounts in channels, the one owner, pairing | Changing who Duq knows |
| `internal/pairing` | The pairing of the owner: the pairing code (`Code`), the person who sends it in the channel made the owner (`Owner`), the person of an identifier made the owner (`OwnerByIdentifier`); imported only by `cmd/duq` | Changing how the owner is paired |
| `internal/identity/identitytest` | The contract of the identity port as one suite of tests, and the identity in memory that passes it; imported by tests only | Testing code that uses the identity, or changing the port |
| `internal/identity/postgres` | The identity in the tables `users` and `channel_accounts` | Changing those tables |
| `internal/secrets` | The secrets port: the store of the keys Duq presents to the outside itself, each named `<kind>/<name>` by the one function of its kind (`channel/<adapter>`, `engine/<adapter>` of an engine without a runtime, `node/<name>`, the hash of a node's key, `connector/<name>`, the values of a connected MCP server's secret headers as one JSON object, `oauth/<name>`, the sign-in to a connected MCP server: its client, token endpoint and token as one JSON object) | Changing what the store of secrets offers |
| `internal/secrets/postgres` | The store of secrets in the table `secrets`, each value sealed with XChaCha20-Poly1305 under `DUQ_STORE_KEY` and bound to its name; imported only by `cmd/duq` | Changing the table `secrets` or the sealing |
| `internal/secrets/secretstest` | The contract of the secrets port as one suite of tests, and the store in memory that passes it; imported by tests only | Testing code that uses the store of secrets, or changing the port |
| `internal/journal` | The journal port (`A-6`): appending and reading the events of the conversation | Changing how facts of the conversation are kept |
| `internal/journal/journaltest` | The contract of the journal port as one suite of tests, and the journal in memory that passes it; imported by tests only | Testing code that uses the journal, or changing the port |
| `internal/journal/postgres` | The journal in the table `events` | Changing the table `events` |
| `internal/nodes` | The nodes port: what the core asks of a node (its information, the switch of the engine of its installation), the errors of a node that is not connected or answers with an error, the node name pattern `NamePattern` and its one check `ValidName`, the digits of a node's key `KeyDigits` the one check of a key's form `ValidKey`, and what the store of secrets keeps of a key, its hash `KeyHash` | Changing what the core asks of a node |
| `internal/nodes/nodestest` | The contract of the nodes port as one suite of tests, and the nodes in memory that pass it; imported by tests only | Testing code that uses the nodes, or changing the port |
| `internal/nodes/link` | The nodes port over the stream a node opens (`LinkService` of `proto/duq/node/v1`): the check of a node's key against the hash under `node/<name>` in the store of secrets, the requests on the stream and their results by request identifier, a result of no known kind or of no waiting request ending the stream; imported only by `cmd/duq` | Changing how the core reaches a node |
| `internal/tools` | The tools port (`A-17`): `Tool` (with its `Consequences` mark, its `Card`, the text the owner approves and the frozen arguments of the approved call, its `Deferred` mark, found by a search instead of being listed to the model, and its `Group`), `Result`, and `Provider`; `EmptySchema`, the input schema of a tool that names none, which `Tool.Schema` gives in place of an empty one; `Arguments`, the arguments of a call, an empty object for a call that names none; `UnknownTool`, the result of a call of a tool not offered | Changing what a tool provider offers |
| `internal/tools/toolstest` | The contract of the tools port and the recording in-memory provider `Memory`; imported by tests only | Testing code that uses tools, or changing the port |
| `internal/discovery` | The discovery of tools wrapping `tools.Provider` (`New`, `Limits`): lists the tools that are not deferred, and, when there is a deferred one, `tool_search` (words scored over the name, the description and the arguments' names; its description lists the groups with their tools' names, or their numbers of tools past `Limits.Listing`), `tool_describe` and `tool_call` (the arguments checked against the tool's schema by `jsonschema-go`, a tool whose schema does not read or resolve answered with an error result and not called, then the call passed on under the tool's own name); imported only by `cmd/duq` | Changing how the model finds and calls a server's tools |
| `internal/approval` | The single safety gate (`A-12`) wrapping `tools.Provider`: free tools run directly, `Consequences` tools record frozen pending approvals, described by the tool's `Card` when it has one and refused when the card refuses, and run only via `ExecuteApproved`; imported only by `cmd/duq`, and by `internal/agent` for the values `Pending` and `Recorder` | Changing how tool calls are gated |
| `internal/connectors` | The ports of the connected MCP servers, which import the standard library and `internal/tools` only: the store of the connectors (`Store`) and of their tools (`ToolStore`), `Connector`, `Tool` and its state `asks`, `free`, `off`, set by the tool's name and kept by a refresh for a tool unchanged; the names of the two transports `StreamableHTTP` and `SSE`; the ports `Servers`, what Duq asks of a connected server, `Registry`, where a server is found by its name, and `Grants`, the kept grant of a server, an opaque JSON object, and its renewal one at a time, with the values they carry (`ports.go`); `ClientDocument`, the one value of Duq's Client ID Metadata Document and of its dynamic registration | Changing what Duq keeps of a server or asks of it |
| `internal/connectors/manager` | The application of the connectors; imported only by `cmd/duq`: `Manager`, the actions that search the catalogue, connect a server, take its key, set its tools' states, list, refresh and remove it, each answering with text (a connection names its tools on one line, without their descriptions), the kept tools that are not off (`Tools`) and the call of one (`Call`), through `catalogue` (`catalogue.go`), where a server is found: the shipped list and the registry, and `vault` (`vault.go`), what Duq keeps of a server in the store of secrets, how the server is reached with it, and the grants of its sign-in, renewed one at a time, and the functions that only build a text (`text.go`), and `Commands` (`command.go`), the commands `/connect`, `/connectors` and `/key` as values of the port `command`; `Provider`, the six managing tools and the kept tools of the connected servers named `<connector>_<tool>`, deferred, of the group of their connector, with the cards of `connectors_connect` (the resolved server, which the approved call connects), `connectors_set_tools` (the tools named) and a server's tool (its connector, host and the first line of its description), asking the manager for the rest; `featured.json`, the servers shipped with Duq, told first; `SignIns` (`signin.go`), the OAuth sign-ins to the servers under way, in memory only by their `state`, given what the authorization server sent by `Authorize` and `Refuse` | Changing what the owner connects or how the model is given a server's tools |
| `internal/connectors/connectorstest` | The contract of the store of connectors and of their tools as one suite of tests, and the store in memory that passes it; imported by tests only | Testing code that uses the store of connectors, or changing the port |
| `internal/connectors/postgres` | The store of connectors in the tables `connectors` and `connector_tools`; imported only by `cmd/duq` | Changing those tables |
| `internal/connectors/mcp` | The client of the connected MCP servers on `github.com/modelcontextprotocol/go-sdk`, the port `connectors.Servers`: one session per call over the streamable HTTP or SSE transport, the server's headers on every request, a call bounded by its timeout, a 401 as `connectors.ErrUnauthorized`, a response longer than its bound as `connectors.ErrTooLarge`, the text of a call's result cut at its bound between characters; the result of a session its work's, a failed close of it logged at the level error with the server's host by the logger `New` takes from `cmd/duq`; `SignIn`, a session bounded by its context alone that signs in by the SDK's `auth.AuthorizationCodeHandler` over the streamable transport, and the kept grant of a server's sessions, given to be kept and taken back as its JSON, renewed through `connectors.Grants` (`oauth.go`); the only importer of `golang.org/x/oauth2`; imported only by `cmd/duq` | Changing how the core talks to an MCP server |
| `internal/connectors/registry` | The client of the official MCP Registry API v0.1, the port `connectors.Registry`: a search and the latest version of a server, only active servers with a remote address, each request bounded by its timeout; imported only by `cmd/duq` | Changing how the catalogue is read |
| `internal/memory`, `internal/tasks` | Ports declared without an adapter | Starting their capabilities |
| `internal/agent` | The application, made of parts with one duty each, built, started and run by `Agent` (`agent.go`): the ledger, the one appender of the journal and its fold, and the one start of a turn (`ledger.go`); the intake, the owner check of every inbound message and approval press, and the one origin `<channel>:<message id>` of an inbound message (`intake.go`); the approvals, the default-channel `channel.Approvals` lifecycle with unanswered-card closing, one decision of an approval for a press and for a new message, and the approved call (`approval.go`); the turns, the turn loop (`turns.go`); the greeter, the greeting of a version (`greet.go`); the event types (including `approval.requested`, `approval.shown`, `approval.decided`, `tool.executed`), an event of a turn folded by the handler of its type from a table, and the table of the kinds of an input (`inputKind`), one entry per kind of what its arrival folds, the text of its turn, its start, what the model sees of it and what precedes its step, built by `New` and kept by the state, a kind it does not hold refused (`events.go`); the gate named by the interface `Gate`, and the gate's view of each step wrapped by the function `Parts.Tools`, so a `tool_call` passes the gate as the tool it names; the context assembly with the mark of a command and its compaction, the system text and the summarising instruction, the silence marker `NO_REPLY` and its rule (`silence.go`), the agent built from all its parts (`Parts`), the commands of the core it is given, run past the journal for a message or a press on a choice `<command>:<argument>` of the owner, and their replies (`command.go`), the draft of a turn (`live.go`), the text told to the owner past the journal (`connect.go`) | Changing how an input becomes an answer |
| `internal/api` | The inbound HTTP adapter: the identifier of every request and its log line (`WithRequestID`), `GET /health`, the lookup `GET /nodes/{name}` on the port `nodes`, and the routes of the public listener, `GET /oauth/client.json` and `GET /oauth/callback` and nothing else, the callback read and answered here and given to the sign-ins through the interface `SignIns` it declares (`public.go`); imported only by `cmd/duq` | Changing what the core serves over HTTP |
| `internal/install` | The application of the installation, with its ports (`ports.go`): `Screen`, `Pairing`, `SignIn`, the terminal, and `Stack`, the stack and the programs that set it up, `Release`, what a deployment adds; `duq install`: the configuration resolved by one order of preference from the existing `.env`, the environment and what the installer found out (`config.go`), the questions, the generated database password, store key and node's key, the placement of an engine (`placed`: its service, its profile, whether its runtime is installed), the public address and its edge asked by one function (`public.go`), the channel's credential, the node's key, the pairing of the owner, the sign-in in the service that runs the engine, the start of the stack and the node; `duq switch`: the engine and its variables written into `.env` and the stack started, without a question (`switch.go`); `duq deploy`: the deployment of a commit's image; imports no adapter, `os/exec` nor `net/http` | Changing what the installer, the switch or the deployment does |
| `internal/install/compose` | The port `Stack` on Docker Compose: the one place where the installer starts a program, in the install directory with the environment it is given, an exit status as `install.ExitError`; imported only by `cmd/duq` | Changing how the installer runs a command |
| `internal/install/screen` | The installer's terminal, the ports `Screen`, `Pairing` and `SignIn` of `internal/install`: the styled dialogue of the Charm stack on a terminal (`Styled`), plain lines without one (`Plain`), chosen by whether there is a terminal (`For`, `ForPairing`, `ForSignIn`, `Terminal`) | Changing what the installer shows |
| `internal/provision` | What the core's commands keep for an installation: the credential of the default channel and its check, the hash of a node's key, and the sign-in of the engine until the provider accepts it; `cmd/duq` parses the flags, opens the store and calls it | Changing `duq credential`, `duq node` or the sign-in loop |
| `internal/publicaddress` | The rule of `DUQ_PUBLIC_URL` (`Valid`), used by the core and the installer | Changing what a public address is |
| `internal/gen` | Go code generated from `proto/` | Never edited by hand |
| `internal/migrations` | The schema of the core's database as embedded goose SQL migrations, from `0001_schema.sql`, applied at start | Adding or changing a table |
| `proto/` | Protobuf message declarations: the gRPC services of a vendor's runtime and of a node's link | Adding or changing a gRPC message |
| `tools/deps/go.mod`, `tools/gitleaks/go.mod` | Separate modules that pin the versions of the development tools | Updating a tool |
| `test/integration` | Integration tests that start one Postgres for the whole run: the migrations, the contract suites against the adapters of Postgres, the built programs at an address nothing listens at, the vendors' CLIs, the pass-through of a pseudo-terminal; nothing under `-short` | Changing a migration, an adapter of Postgres, or what a program does with a system outside it |
| `test/compose` | Tests of the image, of `deploy/compose.yaml` and of the installer on the real Docker Compose; nothing under `-short` | Changing `deploy/compose.yaml` or `Dockerfile` |

## Commands

```
npx --yes @fission-ai/openspec@2.4.1 init --tools antigravity,claude    # create the skills under .agents/ and .claude/
go build ./...                                                     # compile and type-check
go tool -modfile=tools/deps/go.mod golangci-lint run               # lint, format, architecture rules
go tool -modfile=tools/deps/go.mod buf lint proto
go tool -modfile=tools/deps/go.mod buf generate proto --template proto/buf.gen.yaml  # after any change under proto/
go tool -modfile=tools/deps/go.mod govulncheck ./...
go tool -modfile=tools/gitleaks/go.mod gitleaks git .
docker build --build-arg REVISION=$(git rev-parse HEAD) -t ghcr.io/duq-ecosystem/duq:$(git rev-parse HEAD) .  # the image the stack tests use
go test -short -race -count=1 ./...                                # the unit tests; need only the Go toolchain and gcc
go test -race -count=1 -p 1 ./...                                  # all tests; needs Docker, gcc, curl, the image above and the network to the Claude CLI's download
npx --yes @fission-ai/openspec@2.4.1 validate --all --strict
docker compose --file deploy/compose.yaml --env-file .env up -d --wait  # run the stack from .env at the root
docker build -f build/ci/Dockerfile --build-arg GO_IMAGE=$(sed -n 's/^ARG BUILDER=//p' Dockerfile) --build-arg WORKSPACE=$PWD -t duq-ci .  # the pipeline's environment; the pipeline builds it when its inputs change
```

## Workflow

1. One change delivers one capability from `docs/capabilities.md`. The change name is the capability ID.
2. `openspec-propose` writes the change. It is approved before any code is written.
3. `openspec-apply-change` implements it by TDD (Kent Beck, Canon TDD), in this cycle:
   1. list the scenarios to cover;
   2. turn exactly one of them into a test;
   3. run it and see it fail for the reason expected;
   4. write only the code that makes it and every earlier test pass;
   5. refactor, apart from step 4, with the tests green;
   6. repeat from 2 until the list is empty.
4. `openspec-verify-change` checks that the code does exactly what the spec says and nothing more.
5. The change is deployed, and every scenario of its spec delta is verified on the production installation against the
   real Telegram, the real engine runtimes and the real model provider (`A-13`). A defect found there is fixed before
   the capability is called done.
6. `openspec-archive-change` moves the requirements into `openspec/specs/`.

A change must leave an implementer with no open question. Its spec delta states what the user observes; its proposal
states what is stored (every table, with the reason it exists) and what is deliberately absent; its design names every
mechanism. Every requirement has at least one scenario. Scenario titles are unique; a scenario is verified on the
production installation, or, when its title starts with `Pipeline:`, by a pipeline run.

## Boundaries

**Always:**

- Work inside one OpenSpec change. No change directory — no code edit.
- Implement only what the approved spec delta and `tasks.md` state.
- For new behaviour, write the failing test first and see it fail for the right reason. A regression test of behaviour
  that already works may pass on its first run; never break working code to make a test red.
- Cover every scenario of the spec delta whose subject is logic of this repository with a unit test beside the code.
- Write unit tests by default (the test pyramid). A unit test runs in the test's process and passes in any order and
  in parallel. In it, a port of this repository is replaced by its in-memory implementation from the package
  `<port>test` beside it; a program is tested by calling the function its `main` calls; an HTTP handler is called
  with `httptest.NewRecorder`; an HTTP client is given a `http.RoundTripper` of the test; a gRPC pair is joined by
  `bufconn`; time passes by the fake clock of `testing/synctest`.
- Write an integration test only for what a unit test cannot show, and only in two packages: `test/integration` (the
  migrations, an adapter of Postgres by its port's contract suite; one Postgres for the whole run) and `test/compose` (the image, `compose.yaml`, the installer on the real Docker Compose). Both
  start nothing under `go test -short`.
- Work in your own worktree and branch when another agent works in the repository; two agents never edit the same
  files. A branch reaches `master` only by a pull request
  with its checks green, merged by rebase; GitHub deletes the merged branch.
- Keep state that must survive a restart in Postgres, in exactly one place.
- Raise on an unexpected condition. Fail fast.
- Read timeouts, names, URLs, paths, and thresholds from configuration. Each constant has exactly one source.
- Use a maintained library or a standard when one exists; name it in the change.
- Write the minimum code that satisfies the spec.
- Update spec and code in the same change. A mismatch between `openspec/specs/` and the code is a defect.
- Write everything in English: code, comments, specs, docs, commit messages.
- Declare every gRPC message in `proto/` (`A-16`).
- Pin every GitHub Action by commit hash and every container image by digest.

**Stop and report instead of deciding:**

- The spec does not say what to do, or two parts of it disagree.
- The work needs a mechanism the change does not name: timer, timeout, limit, retry, cache, queue, table, flag, filter,
  check.
- The work touches an open question `Q-*` in `docs/architecture.md`.
- The work needs a new dependency, a new process, or a new table that the change does not list.

**Never:**

- Write secrets, keys, tokens, personal data, real hostnames, IP addresses, or personal names into any file or commit
  message. Read the value from an environment variable and add the variable to `deploy/.env.example` with a placeholder.
- Add a mechanism the change does not name.
- Layer a guard, reconciliation, deduplication, or retry over a defect. Fix the place where the defect originates.
- Add a fallback path, a silent default, or a degraded mode.
- Wait with `sleep` or a guessed pause in code or tests. Wait for an event, a signal or a condition; in a test, use an
  injected fake clock. Long polling of an external API, a health check, and waiting for readiness with the tool's own
  mechanism (`docker compose up --wait`) are allowed when the change's design names them.
- Keep restart-surviving state in process memory, or store one fact in two places.
- Leave dead code, commented-out code, debug output, or `TODO` notes.
- Add a setup step beyond the install command of `README.md` and the questions it asks.
- Edit files under `openspec/specs/` directly; they change only when a change is archived.
- Derive a requirement from an older codebase or from "common practice". Requirements come from the project owner.
- Write a test that names a specific adapter or is skipped for one.
- Write a test of `duq deploy`. The deployment is verified by the pipeline run that deploys.
- Write a test that reads the text of `deploy/compose.yaml`, `deploy/.env.example` or `scripts/install.sh`. What they do
  is verified on the real Docker Compose by `test/compose` and on the production installation.
- Write, outside `test/integration` and `test/compose`, a test that is not a unit test: one that starts a container,
  Docker or any other program (`os/exec`), talks to a database or a message broker, opens a network connection or a
  listener (the loopback address included), sleeps, writes a file outside `t.TempDir()`, reads the machine's
  environment, or depends on the order of tests. No container per test or per package, no embedded database or
  broker, no mocking framework.
- Put a stub into the working code (`A-14`): nothing a program of Duq is built from imitates Telegram, an engine
  runtime, a model provider, systemd, Docker or any other system outside this repository. A test may answer for an
  outside system with what it prepares.
- Depend on a specific model runtime outside its adapter (`A-11`).
