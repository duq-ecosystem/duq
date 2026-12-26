# architecture Specification

## Purpose

Duq is one agent. Its core owns the conversation: every fact of a turn is kept in one journal, everything that starts
a turn enters through one inbox, and the model, the channels and everything else outside the core are reached through
ports whose contracts every adapter keeps. This spec states those contracts and the checks that keep the code inside
them.

Scenario titles are unique. A scenario is verified on the production installation against the real services before
its change is archived; a scenario whose title starts with `Pipeline:` is verified by the pipeline run that deploys
it.

## Requirements

### Requirement: The journal records every turn
The core SHALL append every fact of a turn to the table `events` and SHALL never change or delete a row of it. An
answered and delivered turn SHALL leave, in this order: `input.received`, `turn.started`, `model.replied`,
`turn.finished`, `answer.delivered`. A failed turn SHALL leave no `model.replied`, and its `turn.finished` SHALL hold
the cause. Every event after `input.received` SHALL name the `input.received` of its turn.

#### Scenario: Answered turn is recorded
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the table `events` holds five new rows whose types are, by ascending `seq`: `input.received`,
  `turn.started`, `model.replied`, `turn.finished`, `answer.delivered`
- **AND** the first row has `turn` null, and the other four rows have `turn` equal to the `seq` of the first
- **AND** the data of `turn.finished` holds no error

#### Scenario: Failed turn is recorded
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends a message, the engine fails its turn, and the failure message arrives
- **THEN** the types of the new rows in the table `events` are `input.received`, `turn.started`, `turn.finished`,
  `answer.delivered`
- **AND** the data of `turn.finished` holds a non-empty error

### Requirement: Journal events have one form
The data of `input.received` SHALL hold the kind, channel, address and input payload, with the event's origin. The data
of `model.replied` SHALL hold the model's message, the reported token counts and the engine session. A message SHALL
have a role (`user` or `assistant`) and parts of type `text`, `reasoning`, `tool_call` (id, name, arguments) or
`tool_call_response` (id, name, content, `is_error`).

#### Scenario: Events hold the messages of a turn
- **GIVEN** a running core
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the `input.received` row of that turn has the origin `telegram:<update id>`, and its data holds the channel
  `telegram`, the owner's chat identifier as the address, and the message
  `{"role":"user","parts":[{"type":"text","content":"hello"}]}`
- **AND** the data of its `model.replied` holds a message with the role `assistant` whose `text` part is the answer
  the owner received, the input and output token counts the engine reported, and the engine session

#### Scenario: Pipeline: Message parts carry tool calls and tool responses
- **WHEN** an assistant message holding a `reasoning` part, a `tool_call` part, a `tool_call_response` part and a `text`
  part is marshalled to JSON and unmarshalled back
- **THEN** every part's type, call identifier, tool name, arguments, content and error flag round-trip unchanged, and
  `Message.Text()` returns the concatenation of the `text` parts only

### Requirement: The model gets the context from the journal
For every model call the core SHALL give the engine Duq's system text, the latest summary when any, the unsummarised
messages in journal order, the latest post-compaction session when any, and the core's approval-gated `tools.Provider`.
The runtime SHALL get Duq's system text in place of its own, Duq's tools from the request when offered, each with its
name, description and input schema as offered at that call, and none of the runtime's built-in tools.

#### Scenario: Model is told the system text
- **WHEN** the owner sends `What is your name? Answer in one word.`
- **THEN** the answer contains `Duq`

#### Scenario: Model is offered no tools
- **WHEN** the owner asks Duq to run a command on its machine and no tool provider offers a command tool
- **THEN** no command runs, and the owner receives an answer or `Turn failed: the engine returned no text.`

#### Scenario: The model calls a tool by its schema at the first try
- **GIVEN** each engine in turn, and `context7` connected with its tools asking
- **WHEN** the owner tells Duq that the tools of Context7 may run without asking
- **THEN** the first approval card of `connectors_set_tools` carries the arguments `connector` and `state`

#### Scenario: The model learns of a tool offered during the conversation
- **GIVEN** each engine in turn, and no `deepwiki` connected
- **WHEN** the owner asks Duq to connect DeepWiki, approves the card, and then asks, without naming a tool, what a
  public GitHub repository is about according to DeepWiki
- **THEN** the owner receives the approval card of a tool named `deepwiki_…`, and no turn fails

#### Scenario: Pipeline: The Antigravity adapter asks the runtime for Duq's tools whole
- **WHEN** the adapter builds the `_meta` of a new session and of a loaded one
- **THEN** each is `{"antigravity":{"eagerMcpServers":["duq"]}}`

#### Scenario: Pipeline: The Antigravity adapter starts the runtime again for other tools
- **GIVEN** a runtime started with a system text, a bridge address and the tools `a` and `b`
- **WHEN** the next call offers the same, and then offers `a` with another description
- **THEN** the runtime is kept for the first and started again for the second

### Requirement: Every engine adapter gives the runtime the summary
An adapter SHALL give the runtime the summary of a call as the part of the conversation that precedes its messages,
and SHALL report the token counts the runtime reported.

#### Scenario: Engine gives the runtime the summary
- **WHEN** a call with the summary `The user's word is tea.`, the user message `What is my word?` and no session runs
- **THEN** its text contains `tea`

#### Scenario: Engine gives the runtime the summary before the messages
- **WHEN** a call with a summary and the messages of the context runs with no session
- **THEN** the runtime receives the summary as the part of the conversation that precedes the messages

#### Scenario: Engine without a summary gives none
- **WHEN** a call without a summary runs
- **THEN** the runtime receives no summary

#### Scenario: Engine reports the usage of the runtime
- **WHEN** a call runs
- **THEN** it returns the input and output token counts the runtime reported for that call

### Requirement: What a sign-in obtains is kept in the database
A key that the sign-in of an engine without a runtime hands to Duq SHALL be kept sealed in the table `secrets` of
the core's database, under `engine/<adapter name>`, and nowhere else: not in a file and not in `.env`. What the
sign-in of an engine with a runtime obtains is the runtime's own and SHALL be kept in the engine's directory.

#### Scenario: Sign-in survives a new engine directory
- **GIVEN** the engine `native`, signed in
- **WHEN** the engine's directory is emptied and `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login without a database fails
- **GIVEN** the engine `native`, and a database address nothing listens at
- **WHEN** `duq login` runs
- **THEN** it exits with a non-zero status and its error names `DUQ_POSTGRES_DSN`

### Requirement: Scenarios are verified on production
Every scenario of a change SHALL be verified on the production installation against the real Telegram, engine
runtimes and model provider before the change is archived, a `Pipeline:` scenario by the pipeline run that deploys
it. A defect found there SHALL be fixed before the capability is done. The working code SHALL
imitate no system outside the repository; a test may answer for one. The pipeline SHALL call no model and no
platform.

#### Scenario: Change is verified on production before it is archived
- **GIVEN** a change whose code is deployed to the production installation
- **WHEN** the change is archived
- **THEN** every scenario of its spec delta has been observed on the production installation, with the real Telegram
  and the real engine of the scenario

#### Scenario: Repository holds no imitation of an outside system
- **WHEN** the repository is read
- **THEN** no file a program of Duq is built from holds a double, fake, stub or mock of Telegram, of an engine
  runtime, of a model provider, of systemd, of Docker or of any other system outside the repository

#### Scenario: Pipeline: tests pass without credentials
- **GIVEN** a pipeline run that holds no Telegram token, no engine sign-in and no provider key
- **WHEN** it runs the tests
- **THEN** all tests pass and no test has called Telegram, an engine runtime or a model provider

### Requirement: Every engine adapter keeps one contract
Every engine adapter SHALL answer from the request's context: without a session, with a kept or lost session, and in a
new engine instance. It SHALL give the runtime the request's system text and `Request.Tools` (none when nil or empty),
disable and reject every built-in runtime tool without failing the call by it, forward calls to `Request.Tools`
through `Request.Tools.Call`, and answer the next call after a failure or runtime exit.

#### Scenario: Engine answers from a context
- **WHEN** a call with a user message and no session runs
- **THEN** it returns a model message with a text part, and the input and output token counts the runtime reported

#### Scenario: Engine continues its session
- **GIVEN** a call with the user message `My word is tea.` has returned the session S
- **WHEN** a call with that message, the model's answer, the user message `What is my word?` and the session S runs
- **THEN** its text contains `tea` and it returns the session S

#### Scenario: Engine builds a session from a context
- **WHEN** a call with the messages of an earlier exchange in which the user said `My word is tea.`, then the user
  message `What is my word?`, and no session runs
- **THEN** its text contains `tea`

#### Scenario: Engine rebuilds a lost session
- **WHEN** a call with the messages of an earlier exchange in which the user said `My word is tea.`, the user message
  `What is my word?`, and a session the runtime does not know runs
- **THEN** its text contains `tea` and it returns a session other than the one it was given

#### Scenario: Engine resumes a session in a new process
- **GIVEN** a call with the user message `My word is tea.` has returned the session S and the engine has been closed
- **WHEN** a new engine runs a call with that message, the model's answer, the user message `What is my word?` and
  the session S
- **THEN** its text contains `tea` and it returns the session S

#### Scenario: Engine gives the runtime the system text
- **WHEN** a call with the system text `Your name is Duq.` and the user message `What is your name? Answer in one word.`
  runs
- **THEN** its text contains `Duq`

#### Scenario: Engine gives the runtime no tools
- **WHEN** a call with no tools in `Request.Tools` runs
- **THEN** the runtime or the model provider is given no tool, and a runtime none of its built-in tools

#### Scenario: Engine rejects a permission request
- **WHEN** the runtime asks permission to use a built-in tool during a call
- **THEN** the call rejects it, no built-in tool runs, and the call returns the model's next answer
- **AND** a following call is answered

#### Scenario: Pipeline: Remote engine forwards tool listings and tool calls over gRPC
- **GIVEN** a `remote.Client` and `remote.Server` joined over `bufconn`, where the request carries a `tools.Provider`
  offering `ping` and the served engine calls `req.Tools.Call(ctx, "ping", {"x":1})`
- **WHEN** `Step` runs on the client
- **THEN** the served engine sees `ping` in `req.Tools.List`, its `Call` reaches the client's `tools.Provider` and
  receives its result, and `Step` returns the served engine's reply

#### Scenario: Engine reports a runtime failure
- **WHEN** the runtime reports an error during a call
- **THEN** the call returns an error
- **AND** a following call is answered

#### Scenario: Engine reports a runtime that exits
- **WHEN** the runtime exits during a call
- **THEN** the call returns an error
- **AND** a following call is answered

### Requirement: Every channel adapter keeps one contract
Every channel adapter SHALL hand over each text message of its owner in the place it serves, SHALL offer again a
message the receiver did not accept, and SHALL send a text to the address of a message it handed over.

#### Scenario: Channel hands over an inbound message
- **WHEN** the owner writes `hello` in the place the channel serves while the channel receives
- **THEN** the channel hands over one message with the text `hello`, a non-empty identifier and a non-empty address

#### Scenario: Channel offers again a message that was not accepted
- **GIVEN** the owner has written `hello` and the receiver refused it with an error
- **WHEN** the channel, whose receiving ended with that error, receives again
- **THEN** it hands over a message with the same identifier and the text `hello`

#### Scenario: Channel sends a text to an address
- **GIVEN** the channel has handed over a message with the address A
- **WHEN** the text `hi` is sent through the channel to A
- **THEN** the owner sees `hi` in the place the message came from

### Requirement: The default model of the engine claude is Opus
The table of models SHALL name `claude-opus-5-5` for the level `default` of the engine adapter `claude`.

#### Scenario: Claude engine calls Opus by default
- **GIVEN** a running core whose engine is `claude`
- **WHEN** the owner sends a message
- **THEN** the engine's call names the model `claude-opus-5-5`

### Requirement: A failure the runtime reports fails the call with its text
When an engine's runtime reports the failure of its model request in place of an answer, the call SHALL fail with an
error that holds the runtime's own text of that failure. The Antigravity runtime reports it as a message chunk that
begins, after its white space, with `⚠`, and a prompt that ends with no token counts; that call SHALL fail with
`the engine reported no usage. The Antigravity CLI said: <the chunk's text without the white space around it>`.

#### Scenario: Pipeline: The Antigravity runtime's failed request fails the call with its text
- **WHEN** during a prompt the Antigravity runtime sends the message chunk
  `\n⚠ There was a network issue connecting to the server, please try again.\n` and ends the prompt with `end_turn`
  and no usage, as the recording `failed` holds it
- **THEN** the call returns an error whose text is `the engine reported no usage. The Antigravity CLI said: ⚠ There
  was a network issue connecting to the server, please try again.`

### Requirement: A tool call with arguments that are not JSON is answered to the model

When the model calls a tool with arguments that are not a JSON value, the engine adapter SHALL NOT call the tool. It
SHALL answer the model with a tool error that says the arguments are not JSON, and the message kept in the journal
SHALL hold those arguments as a JSON string. The turn SHALL go on.

#### Scenario: Pipeline: The native engine answers a malformed tool call

- **GIVEN** the `native` engine with a transport whose first stream calls `read_note` with the arguments `{"path":`
  and whose second stream returns `Done.`
- **WHEN** `Step` runs with `Request.Tools` offering `read_note`
- **THEN** `read_note` is not called, the second request carries a tool message saying the arguments are not JSON,
  the reply holds the call with the arguments `"{\"path\":"`, and the reply is marshalled without an error

### Requirement: A failure of the core inside a tool call fails the step

When `Request.Tools.Call` returns an error, every engine adapter SHALL fail the step with that error. A result that
is an error of the tool SHALL still go to the model.

#### Scenario: Pipeline: The bridge fails the step on a core error

- **GIVEN** an adapter of a vendor's runtime whose provider returns an error from `Call`
- **WHEN** the runtime calls that tool through the MCP bridge during a step
- **THEN** the step returns that error

### Requirement: A command of the core is a value given to the application

The application SHALL know no command of the core by name. It SHALL take its commands as values of one interface
and run the one whose name the owner's message or press carries. A message of the owner with any other command SHALL
enter the journal as an input of the kind `message`. A press of anybody but the owner, or on a choice of no command,
SHALL be ignored.

#### Scenario: Pipeline: The agent runs a command it was given

- **WHEN** the agent is built with a command named `probe` and the owner sends `/probe one two`
- **THEN** the command runs once with the words `one` and `two`, its reply is sent to the owner, and the journal
  gains one `input.received` of the kind `command` and the events of its turn

#### Scenario: Pipeline: A press on a choice runs its command

- **WHEN** the owner presses a choice whose identifier is `probe:one`
- **THEN** the command `probe` runs once with the word `one`

#### Scenario: Pipeline: A stranger's press runs nothing

- **WHEN** somebody who is not the owner presses a choice whose identifier is `probe:one`
- **THEN** no command runs and nothing is sent

#### Scenario: The owner switches the engine as before

- **WHEN** the owner sends `/engine` and presses the button of another engine
- **THEN** Duq shows the engine it runs on with a button for every other engine, and after the press tells that it
  switches and answers on the chosen engine

#### Scenario: The owner lists the connectors as before

- **WHEN** the owner sends `/connectors`
- **THEN** Duq answers with the list of the connected servers, and the journal keeps of the message one input of
  the kind `command` with its turn

### Requirement: The application is built only from all its parts

The application SHALL refuse to be built when a part it needs is absent, when its default channel is not among its
channels, or when two of its channels or two of its commands have one name; the error SHALL name what is wrong. The
approval gate SHALL have no behaviour for an absent provider.

#### Scenario: Pipeline: The agent is not built without its gate

- **WHEN** the agent is built from parts without the approval gate
- **THEN** it is not built and the error names the gate

#### Scenario: Pipeline: Two commands of one name are refused

- **WHEN** the agent is built with two commands named `probe`
- **THEN** it is not built and the error names `probe`

#### Scenario: Pipeline: Two channels of one name are refused

- **WHEN** the agent is built with two channels named `example`
- **THEN** it is not built and the error is `agent: two channels named "example"`

### Requirement: The name of a node is checked in one place

The port of the nodes SHALL offer a node's name and a node's key as values, `nodes.Name` and `nodes.Key`, each built
only by its parser; every program and adapter that takes a name or a key SHALL take the value, and none SHALL check
a text itself.

#### Scenario: Pipeline: The check takes a name of the pattern and refuses any other

- **WHEN** `nodes.ParseName` is given `server`, `my-laptop-2`, the empty name, `Server` and `a--b`
- **THEN** it returns a name for the first two and `nodes.ErrInvalidName` for the other three

#### Scenario: The node of the server stays connected under its name

- **WHEN** the core runs after the deployment and the owner sends `/engine` and presses the button of another engine
- **THEN** the core reaches the node `server` and Duq switches the engine as before

### Requirement: The model's message and an approval's fields have one source

The message of the model that an engine adapter returns from a step SHALL be built by one function of the engine
port. The fields of an approval SHALL be declared by one type. A file Duq replaces SHALL be written by one function, which leaves the file whole or
untouched. A variable that must be above zero SHALL be marked so on the field that reads it, and refused by the
reader of the variables.

#### Scenario: Pipeline: The model's message is built by one function

- **WHEN** the function is given a thought, its reasoning and a text
- **THEN** it returns the assistant's message of a reasoning part and a text part, in that order
- **AND** without a thought it returns the text part alone, and without a text the reasoning part alone

#### Scenario: Pipeline: A requested approval keeps its keys in the journal

- **WHEN** a step requests an approval
- **THEN** the event `approval.requested` holds the keys `id`, `channel`, `address`, `tool`, `description` and
  `arguments`

#### Scenario: Pipeline: A replaced file is whole or untouched

- **WHEN** the function writes a content and a mode to a path that holds an older file
- **THEN** the path holds the content with the mode, and its directory holds no other file

#### Scenario: Pipeline: A variable that must be above zero is refused where it is read

- **WHEN** the variables are read into a struct whose field `DUQ_X` is marked as above zero, and `DUQ_X` is `0`
- **THEN** the reading fails with the text `DUQ_X: not above zero: 0`

#### Scenario: The owner talks to Duq and approves an action as before

- **WHEN** the owner asks for a tool of a connected server that asks, and approves its card
- **THEN** the card shows the tool, its description and its arguments, and the answer follows the approval

### Requirement: The connectors' manager holds the owner's actions only

Where a server is found and what Duq keeps of a server in the store of secrets SHALL each be a type of its own. The
manager of the connectors SHALL call neither the registry nor the store of secrets itself.

#### Scenario: Pipeline: A shipped server resolves without the registry

- **WHEN** the catalogue resolves the name of a server of the shipped list
- **THEN** it returns the server's name, title, address and transport, and the registry is not asked

#### Scenario: Pipeline: A server is reached with its kept key

- **WHEN** the keys of a connector are kept and the connector declares a required header that is asked of the owner
- **THEN** the server the connector is reached by carries the header with the kept value

#### Scenario: Pipeline: Forgetting a server removes its key and its grant

- **WHEN** a connector with kept keys and a kept grant is forgotten
- **THEN** the store of secrets holds neither

#### Scenario: The owner uses and lists the connected servers as before

- **WHEN** the owner sends `/connectors`, asks Duq a question a free tool of a connected server answers, and asks
  one a tool that asks answers
- **THEN** Duq lists the servers, answers the first with the tool's result, and shows a card for the second and
  answers after the approval

### Requirement: The application separates its duties and does not import discovery

The application SHALL be made of parts with one duty each: one keeps the journal and its fold, one takes what
arrives from the channels and runs nothing, one leads the approvals, one runs the turns and the commands in the
journal's order, one greets a version. The application SHALL name the approval gate by an interface it declares and
SHALL be given the wrapping of a turn's tools; it SHALL NOT import the discovery of tools.

#### Scenario: Pipeline: The application is not built without the wrapping of a turn's tools

- **WHEN** the application is built from parts without the wrapping of a turn's tools
- **THEN** it is not built, with the error `agent: no Tools`

#### Scenario: Pipeline: The application does not import the discovery of tools

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/discovery` anywhere but `cmd/duq`

#### Scenario: The owner talks to Duq, approves an action and runs a command as before

- **WHEN** the owner sends a message, asks for a tool of a connected server that asks and approves its card, and
  sends `/connectors`
- **THEN** the message is answered, the answer follows the approval, and the connectors are listed

### Requirement: The connectors name their servers and their registry by ports

The connectors SHALL declare the port of the connected MCP servers and the port of the registry of servers, with the
values they carry, and SHALL be given both. The connectors SHALL NOT import the client of the servers or the client
of the registry; only the composition root SHALL import them.

#### Scenario: Pipeline: The connectors do not import their clients

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/connectors/mcp` or of `internal/connectors/registry` anywhere but
  `cmd/duq`

#### Scenario: Pipeline: A kept sign-in keeps its form

- **WHEN** the client of the servers keeps a sign-in
- **THEN** what it gives to be kept is the JSON object with the keys `client_id`, `client_secret`, `token_url`,
  `auth_style` and `token` it was

#### Scenario: The owner uses a connected server and the catalogue as before

- **WHEN** the owner sends `/connectors`, asks for a tool of a server connected by a sign-in and approves its card,
  and asks Duq to search the catalogue for a word
- **THEN** the connectors are listed, the tool's answer follows the approval, and servers of the registry are named

### Requirement: The engine port holds no logic of its adapters

The engine port package SHALL hold interfaces, values and their constructors. What the adapters share to bound a
step and to keep a runtime SHALL be in packages only the adapters import; the start of a program in a process group
of its own, killed whole, SHALL be `internal/child`, which only `internal/engine/process` and
`internal/connectors/packages` import. An engine adapter SHALL read nothing of the machine's environment past its
configuration.

#### Scenario: Pipeline: The shared code of the adapters is imported by the adapters only

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/step` anywhere but `internal/engine/native`,
  `internal/engine/claude`, `internal/engine/antigravity` and `internal/engine/process`, and an import of
  `internal/engine/process` anywhere but `internal/engine/claude` and `internal/engine/antigravity`, and an import of
  `internal/child` anywhere but `internal/engine/process` and `internal/connectors/packages`

#### Scenario: The owner talks to Duq on the engine of a vendor's CLI as before

- **WHEN** the owner asks for a tool of a connected server, approves its card, and then sends `/engine`
- **THEN** the tool's answer follows the approval, and the engines are offered as choices

### Requirement: The ports of the connectors and their application are two packages

The package of the connectors' ports SHALL hold interfaces, values and their errors and SHALL import the standard
library and the tools port, whose result a call of a server returns. The application of the connectors SHALL be a package no adapter imports. Every interface of the
connectors SHALL have at most five methods.

#### Scenario: Pipeline: The ports of the connectors import no application

- **WHEN** the linter runs
- **THEN** it refuses, in `internal/connectors`, an import of anything but the standard library and `internal/tools`, and refuses an
  import of `internal/connectors/manager` anywhere but `cmd/duq`

#### Scenario: Pipeline: A name that is no tool is an error result

- **WHEN** the provider of the connectors is called with a name that is no tool
- **THEN** it returns the error result every provider of tools gives for an unknown tool, and no error

#### Scenario: Pipeline: Of two sessions only the first renews a token

- **WHEN** two sessions of one server find their token expired
- **THEN** the first renews it and keeps the grant, and the second takes the kept grant

### Requirement: Every package has an import rule
Every Go package of this repository outside `internal/gen` and the tests' packages SHALL be matched by a strict depguard rule. `internal/gen` and gRPC SHALL be importable only by the adapters of a gRPC service and the composition roots. `internal/channel/node` and `internal/voice/brain` SHALL replace `internal/channel/voice` and `internal/voice/acpserver`, and all communication between `P-1` and `P-7` SHALL use gRPC `VoiceService` over the internal `voice` network without ACP.

#### Scenario: Pipeline: A package without a rule fails the linter's own check
- **WHEN** `golangci-lint run` runs on `internal/channel/node` and `internal/voice/brain`
- **THEN** all depguard rules pass with zero issues

#### Scenario: Pipeline: A port may not import the generated code
- **WHEN** a file of `internal/nodes` imports `internal/gen/duq/node/v1`
- **THEN** the linter refuses it

### Requirement: The composition roots hold wiring only

A composition root SHALL read configuration, build adapters and hand them to the application. The pairing of the
owner SHALL be a package of its own that the composition root calls. Where an engine's sign-in is kept SHALL be
decided in one place.

#### Scenario: Pipeline: A person who sends the pairing code becomes the owner

- **WHEN** the pairing is given a code and a person sends that code in the channel
- **THEN** the identity holds that person's account as the owner's, and the person is returned

#### Scenario: Pipeline: The sign-in of an engine has one place

- **WHEN** the place of an engine's sign-in is asked for an adapter without credentials, with a runtime, and without
  one
- **THEN** it is nowhere, the file of the engine's directory, and the store of secrets

### Requirement: The installer reaches the outside through what it is given

The installer and its screen SHALL take the environment and the HTTP transport they use from their options.

#### Scenario: Pipeline: The installer reads no environment of its own

- **WHEN** the linter runs
- **THEN** it refuses a call of `os.Environ` or `os.Getenv` and a use of `http.DefaultTransport` or
  `http.DefaultClient` under `internal/install`

#### Scenario: The owner switches the engine and back

- **WHEN** the owner sends `/engine`, chooses another engine, sends a message, and chooses the first engine again
- **THEN** Duq answers on the chosen engine, and after the second choice on the first engine

### Requirement: The stored form of an event is declared where it is stored

An event of the journal SHALL be a struct of `internal/agent` whose fields and JSON names are declared there; it
SHALL embed or hold no struct of `internal/approval` and no value type of `internal/channel`.

#### Scenario: Pipeline: The events read what was stored before

- **WHEN** the events `approval.requested`, `approval.shown` and `approval.decided` are folded from the JSON the
  present version stores, given as literal text in the test
- **THEN** the state is the same as today's, and storing the same facts again gives the same JSON

#### Scenario: An approval asked before the deployment is decided after it

- **WHEN** a tool call waits for the owner's approval, the new version is deployed, and the owner presses Approve
- **THEN** the tool runs and Duq answers

### Requirement: The arguments of a tool are checked by one function

A call's arguments SHALL be checked against the tool's input schema by `internal/toolschema` alone, for a found
tool and for a managing tool of the connectors.

#### Scenario: Pipeline: A managing tool refuses an argument it does not take

- **WHEN** `connectors_remove` is called with `{"connector":"notion","force":true}`, with `{"connector":""}` and
  with `[]`
- **THEN** each call is answered with an error result that names what is wrong, and nothing is removed

#### Scenario: The model manages a connector as before

- **WHEN** the new version is deployed and the owner asks Duq to turn a tool of a connected server off and on
- **THEN** the cards appear and the tool's state changes

### Requirement: What the standard library gives is not written again

The five places named in the change `small-wheels` SHALL use the standard library or the library already in use.

#### Scenario: Pipeline: A value that must be above zero is refused when it is read

- **WHEN** a program is started with `DUQ_ENGINE_TIMEOUT=0`
- **THEN** it ends with the same line as today, naming the variable and `not above zero`

#### Scenario: Pipeline: A replaced file is synced before it takes its name

- **WHEN** `atomicfile.Write` replaces a file
- **THEN** the new content is in the file under its name, with its mode, and no temporary file is left

#### Scenario: The core answers after the deployment

- **WHEN** the new version is deployed with the engine of a vendor's runtime and the owner sends a message
- **THEN** Duq answers

### Requirement: The application is tested through what it offers and stops in one place

The tests of the application SHALL enter it through its constructor, its start, its run, its telling and the
channel's receiving, on the in-memory implementations of its ports. The end of the core's context SHALL be told
apart from a failure in the runner alone.

#### Scenario: Pipeline: A message handed to the channel is answered by the running agent

- **GIVEN** the agent running on the in-memory channel, engine and journal
- **WHEN** the channel receives a message of the owner
- **THEN** the channel is sent the engine's answer, and the journal holds the turn

#### Scenario: Pipeline: A core that is stopped during a turn records no failure

- **GIVEN** the agent running a turn whose engine waits
- **WHEN** the context of the run ends
- **THEN** the run returns no error, and the journal holds no finished turn with an error

#### Scenario: The owner talks, approves and commands as before

- **WHEN** the new version is deployed, and the owner sends a message, approves a tool with consequences, rejects
  another, and sends `/engine`
- **THEN** each is answered as before the change

### Requirement: What the adapters of a vendor's runtime share is written once

The step bounded by its timeout, the kept process started again when it is gone, the offer of a step's tools
through the bridge, the taking of its parts, the end of a step at an error of its tools and the stop of the runtime
of a step that failed SHALL be written once, outside the adapters; an adapter SHALL hold only what is its vendor's,
and SHALL stop its runtime for no failure of its own.

#### Scenario: Pipeline: A step past its timeout stops what it left running

- **GIVEN** a step that does not end, and a timeout
- **WHEN** the timeout passes on the fake clock
- **THEN** the step ends with the timeout's error, and what it left running is stopped

#### Scenario: Pipeline: A step whose caller is gone ends with the caller's error

- **GIVEN** a step that does not end
- **WHEN** the caller's context ends before the timeout
- **THEN** the step ends with the context's error, and what it left running is stopped

#### Scenario: Pipeline: A step that answers after its context ended still stops and fails

- **GIVEN** a step whose function returns no error after its bounded context has already ended
- **WHEN** `step.Timed` finishes
- **THEN** it returns the ended context's error joined with the error of `stop`, and calls `stop`

#### Scenario: Pipeline: A step that fails within its time stops what it left running

- **GIVEN** a step that returns the error `E` before its timeout, and a stop that returns the error `S`
- **WHEN** the step is run within the timeout
- **THEN** it ends with `E` joined with `S` and not with the timeout's error, and the stop was called

#### Scenario: The owner is answered on a subscription runtime as before

- **WHEN** the new version is deployed, the engine is switched to a subscription runtime, and the owner sends a
  message that needs a tool of Duq
- **THEN** the draft shows the thinking, the tool is offered and run through the approval as before, and the
  answer arrives

### Requirement: Every goroutine has a waiter

A goroutine the core or a runtime's process starts SHALL be waited for by the value that started it before that
value's close returns.

#### Scenario: Pipeline: The core's stop waits for a sign-in under way

- **WHEN** the sign-ins are closed while a sign-in runs
- **THEN** the close returns only after that sign-in ended

#### Scenario: Pipeline: A closed process logs nothing later

- **WHEN** a runtime's process is closed
- **THEN** the reader of its standard error has ended before the close returns

### Requirement: No panic outside main

Code outside a `main` package SHALL NOT call `panic`.

#### Scenario: Pipeline: The linter refuses a panic outside main

- **WHEN** the linter runs
- **THEN** it refuses a call of `panic` outside `cmd` and tests

### Requirement: A refusal is not an empty value

A function that may refuse SHALL say so by a result of its own.

#### Scenario: Pipeline: A refused credential is told apart from an accepted one

- **WHEN** a channel's credential is checked and refused
- **THEN** the check returns that it is refused with the reason, and an accepted one returns that it is accepted

#### Scenario: The owner is answered after the rules are kept

- **WHEN** the new version is deployed and the owner asks for a tool of a connected server and approves its card
- **THEN** Duq answers with the tool's result

### Requirement: The node has an application package

What the node does for the core SHALL be the exported package `pkg/node`, which imports no program of the machine and
no file. What the application asks of the machine SHALL be implemented in `internal/node/host` and `pkg/node/local`.
`cmd/duq-node` SHALL hold the configuration, the connection and the wiring, and no adapter.

#### Scenario: Pipeline: The node's application reaches nothing of the machine

- **WHEN** the linter runs
- **THEN** it refuses `os`, `os/exec`, `net`, `net/http` and `syscall` in `pkg/node`, and `os/exec` and `net` in
  `cmd/duq-node`

### Requirement: A port holds only what the application asks

The packages `internal/engine` and `internal/channel` SHALL declare only what `internal/agent` asks of an engine and
of a channel. What an adapter declares to the composition root and the installer SHALL lie in a package below the
port that the application does not import. A package that takes a port SHALL take the port's interface: it SHALL
NOT declare a copy of a part of it. An interface SHALL have a second implementation: another adapter, or a double
the tests give it.

#### Scenario: Pipeline: The application cannot import what an adapter declares

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/adapter` or `internal/channel/adapter` in `internal/agent`

#### Scenario: Pipeline: The summary block is in the request

- **WHEN** the agent runs a step of a conversation that has a summary
- **THEN** the request's summary is the block `<conversation_summary>` holding the summary

#### Scenario: Pipeline: The consumers of the ports run on the ports in memory
- **WHEN** the unit tests of `internal/api`, `internal/pairing` and `internal/nodes/link` run
- **THEN** the lookup of a node is given `nodestest.New()` as `nodes.Nodes`, the pairing `identitytest.New()` as
  `identity.Identity`, and the link `secretstest.New()` as `secrets.Store`, and all pass

### Requirement: The inner packages reach nothing of the machine

The entities, the ports and the applications SHALL NOT import `net`, `net/http`, `os`, `os/exec`, `database/sql` or
`syscall`; `internal/pairing`, `internal/command/enginecommand` and `internal/toolschema` are among them. An engine
adapter SHALL be imported only by `internal/engine/registry`.

#### Scenario: Pipeline: The linter refuses the machine in an inner package

- **WHEN** the linter runs
- **THEN** it refuses those imports in `internal/dialog`, every port, `internal/agent`, `internal/approval`,
  `internal/discovery`, `internal/connectors/manager`, `internal/pairing`, `internal/command/enginecommand` and
  `internal/toolschema`, and an import of an engine adapter elsewhere than the registry

#### Scenario: The owner is answered and offered the engines after the ports are narrowed

- **WHEN** the owner sends a message and then `/engine`
- **THEN** Duq answers, and offers the other engines

### Requirement: The table of models is checked at the start

The core SHALL refuse to start when a level of the table of models does not name a model for exactly the
registered engine adapters.

#### Scenario: Pipeline: A table that misses an adapter stops the core

- **GIVEN** a table of models whose level `default` names no model for a registered adapter
- **WHEN** the table is checked against the registered adapters
- **THEN** the check fails and names the level and the adapter

#### Scenario: The owner is answered after the deployment

- **WHEN** the new version is deployed and the owner sends a message
- **THEN** Duq answers

### Requirement: No variable of a configuration struct is skipped

The reader of a configuration struct SHALL refuse, with an error that names the field, a struct that holds an
unexported field tagged `env`, or an unexported struct field that holds such a field at any depth. No field tagged
`env` SHALL be skipped without an error.

#### Scenario: Pipeline: A variable the reader cannot reach refuses its struct

- **WHEN** a configuration struct holding an unexported struct field whose field is tagged `env` is read
- **THEN** the reader ends with an error that names the unexported field, and reads nothing

#### Scenario: Pipeline: A variable of a nested struct that does not parse is named

- **WHEN** a configuration struct holding an exported, named (not embedded) struct field whose variable has a value
  that does not parse is read
- **THEN** the reader ends with an error that starts with the name of that variable

### Requirement: A port holds none of its adapter's protocol

The port `nodes` SHALL NOT declare the metadata a node opens its tunnel with, and the port `secrets` SHALL NOT declare
the size of the key of the store's cipher. The metadata SHALL be written once, in a package that only the core's side
of the tunnel and the node import; the size SHALL be declared by the adapter of the store, and the installer SHALL be
given it.

#### Scenario: Pipeline: Only the two sides of the tunnel import its metadata

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/tunnel` in `internal/nodes` and in `internal/agent`

#### Scenario: Pipeline: A node that opens its tunnel with its name and key is reached

- **WHEN** a node opens its tunnel with its name and the key whose hash the store keeps under its name
- **THEN** the core reaches it under that name

#### Scenario: Pipeline: The installer generates the store's key of the size it is given

- **WHEN** the installer writes a new `.env` and is given the size of the store's key
- **THEN** `DUQ_STORE_KEY` is twice that many hexadecimal digits

### Requirement: Production answers by the engine the core calls
The production server SHALL answer the owner by the engine the core calls: the model provider for an engine without
a runtime, and the runtime in the container of the service `engine` for an engine with one, signed in with
`duq login`.

#### Scenario: Production answers through the core's engine
- **GIVEN** the deployment job of a commit is green and the engine is signed in
- **WHEN** the owner writes `Reply with the single word: pong` to the bot in Telegram
- **THEN** the owner's chat receives a message whose text contains `pong`
- **AND** the production journal holds that turn's five events, the last one `answer.delivered`
- **AND** after the owner writes `What is your name? Answer in one word.`, the chat receives a message whose text
  contains `Duq`
- **AND** after the core's container is restarted and the owner writes
  `Which single word did I ask you to reply with?`, the chat receives a message whose text contains `pong`

### Requirement: An origin the journal holds is a repeat
An input SHALL become a turn only as one `input.received` of the journal, which names its origin:
`<channel>:<message id>` for what a channel hands over, `version:<version>` for a version. The core SHALL append one
`input.received` per origin: an input whose origin the journal holds SHALL be confirmed to the channel and change
nothing. No broker and no second store SHALL hold an input.

#### Scenario: Input published twice is recorded once
- **GIVEN** a running core
- **WHEN** the channel hands the core twice the same message of the owner, with an origin O that the journal does not
  hold and the text `hello`
- **THEN** the owner receives exactly one answer
- **AND** the table `events` holds exactly one row with the origin O

### Requirement: duq login signs the engine in with the variables its engine uses
`duq login` SHALL read `DUQ_ENGINE` and `DUQ_ENGINE_TIMEOUT`; for an engine with a runtime also `DUQ_ENGINE_COMMAND`
and `DUQ_ENGINE_DIR`; for one without, `DUQ_ENGINE_URL`, `DUQ_POSTGRES_DSN` and `DUQ_STORE_KEY`. It SHALL run that
engine's sign-in on the caller's terminal and exit with 0 when it is accepted. An absent or wrong variable, or a
failed sign-in, SHALL end it with one line `duq: <error>` and the exit code 1.

#### Scenario: Login signs the runtime in
- **GIVEN** `DUQ_ENGINE_COMMAND` naming the engine's runtime and an empty directory as `DUQ_ENGINE_DIR`
- **WHEN** `duq login` is run and its sign-in is completed
- **THEN** it exits with code 0
- **AND** a core started with the same variables answers the owner

#### Scenario: Login reports a missing runtime
- **GIVEN** `DUQ_ENGINE_COMMAND` naming a file that does not exist
- **WHEN** `duq login` is run
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_ENGINE_COMMAND`

#### Scenario: Pipeline: A kept sign-in that cannot be read names the engine's directory
- **GIVEN** an engine with a runtime whose `DUQ_ENGINE_DIR` holds a directory where the file of its sign-in is
- **WHEN** `duq login --status` is run
- **THEN** it exits with code 2 and standard error is one line that starts with `duq: DUQ_ENGINE_DIR: `

#### Scenario: Extra argument after login
- **WHEN** `duq login extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

### Requirement: The table of models names every level for every adapter
`internal/models/models.json` SHALL be the only place that names a model: for each of the levels `default`, `cheap`
and `strong`, the model of every registered engine adapter and of no other. The process that runs the engine, the
core for an engine without a runtime and `duq engine` for one with, SHALL check the table against the registered
adapters at its start and make every call on the model of the level `default`; none SHALL read a model from its
environment.

#### Scenario: Core calls the model of the default level
- **GIVEN** a running core
- **WHEN** the owner sends a message
- **THEN** the engine's call names the model the table names for the level `default` of the core's engine

#### Scenario: Pipeline: A table that lacks a model of an adapter is refused
- **WHEN** a table whose level `cheap` names no model for the adapter `a` is checked against the adapters `a` and `b`
- **THEN** the check fails with `models.json: the level "cheap" names no model for the engine adapter "a"`

#### Scenario: Pipeline: A table that names an adapter nobody registered is refused
- **WHEN** a table that names a model of the adapter `c` at every level is checked against the adapters `a` and `b`
- **THEN** the check fails, and its error names the level and `c`

### Requirement: The core has ports, an application, adapters and composition roots
A port package SHALL hold interfaces, their values and the constructors of those values; it SHALL import no adapter
and none of `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall`. The application SHALL import ports
only. An adapter SHALL lie below its port and be imported only by a registry or a composition root. `cmd/duq` and
`cmd/duq-node` SHALL hold wiring and no use case, and nothing SHALL import them.

#### Scenario: Pipeline: A port that reaches the network fails the linter
- **WHEN** the linter checks a file of a port package that imports `net/http`
- **THEN** it fails

### Requirement: Every package has one strict import rule
The linter SHALL hold one strict rule per package under `internal/` and `cmd/`, allowing exactly its imports, and a
last rule refusing every import of this module to a package no rule names. Each double `<port>test` and each adapter
of Postgres SHALL have a rule of its own; the last rule SHALL name each package it leaves to another rule by its path,
not by a pattern. `docs/architecture.md` SHALL state the layers and name the linter configuration as the one list of
imports.

#### Scenario: Pipeline: A package without a rule fails the linter
- **WHEN** the linter checks a new package under `internal/` that imports a package of this module and that no rule
  names
- **THEN** it fails

#### Scenario: Pipeline: A new directory of doubles without a rule fails the linter
- **WHEN** the linter checks a new package `internal/<port>/<port>test` that imports a package of this module and
  that no rule names
- **THEN** it fails

### Requirement: architecture is built of these packages
The capability SHALL be built of `internal/dialog` (the values of a conversation), `internal/journal` (the port of
the journal), `internal/journal/postgres` (the journal in Postgres), `internal/tools` (the port of the tools) and
`internal/models` (the table of models), with the doubles `internal/journal/journaltest` and
`internal/tools/toolstest`. All but the adapter of Postgres SHALL import the standard library only.

#### Scenario: Pipeline: The linter holds the imports of the packages of architecture
- **WHEN** the linter runs on the repository
- **THEN** the rules of `internal/dialog`, `internal/journal`, `internal/tools` and `internal/models` allow the
  standard library alone, and the linter reports nothing

### Requirement: The adapter of the journal is imported by the composition root alone
`internal/journal/postgres` SHALL import the standard library, `internal/journal` and `github.com/jackc/pgx/v5`, and
SHALL be imported only by `cmd/duq` and `test/integration`. `internal/models` SHALL be imported only by `cmd/duq`.
The packages `journaltest` and `toolstest` SHALL be imported by test files only.

#### Scenario: Pipeline: The application cannot import the journal of Postgres
- **WHEN** the linter checks a file of `internal/agent` that imports `internal/journal/postgres`
- **THEN** it fails

### Requirement: The values of a conversation
`internal/dialog` SHALL declare `Role` (`user`, `assistant`), `PartType` (`text`, `reasoning`, `tool_call`,
`tool_call_response`), `Part`, `Message` with its text and whether it holds a tool part (`HasToolParts`),
`TextMessage`, the message of one text part, and `Usage`, the input tokens, the output tokens and the input tokens
read from a prompt cache. Their JSON SHALL be the stored form of a message and SHALL keep its keys.

#### Scenario: Pipeline: A message with a tool part says so
- **WHEN** `HasToolParts` is asked of a message of one text part, and of a message that holds a `tool_call` part
- **THEN** it answers false for the first and true for the second

### Requirement: The port journal
`journal.Journal` SHALL have `Append` (all or none, `ErrDuplicate` on held `Origin`, context error if ended) and
`Read` (events with `Seq` above a given one, in order). `journal.Records` SHALL have `Turns(ctx, Query) ([]Turn, error)`
returning turns newest first, each holding its `Recorded` events (with UTC `At`) in ascending `Seq` order.

#### Scenario: Pipeline: An append with a held origin adds none of its events
- **GIVEN** a journal that holds an `input.received` with the origin `o`
- **WHEN** one append carries an event without an origin and an `input.received` with the origin `o`
- **THEN** it returns `journal.ErrDuplicate`, and the journal holds what it held

#### Scenario: Pipeline: An append in an ended context appends nothing and returns the context's error
- **GIVEN** an empty journal, in memory and in Postgres, and a context that was cancelled
- **WHEN** an `input.received` is appended in that context
- **THEN** `Append` returns an error that is `context.Canceled`, and the journal holds no event

#### Scenario: Pipeline: Turns returns turns newest first and by single turn
- **GIVEN** a journal in memory and in Postgres holding multiple turns with child events
- **WHEN** `Turns` is called with `Limit`, `Before`, `Until`, and `Turn`
- **THEN** it returns matching turns newest first with events in ascending `Seq` order and UTC timestamps, and returns
  empty for an unknown or non-turn `Turn`

### Requirement: The port tools
`tools.Provider` SHALL have `List`, the tools it offers, each with its `Call`, and `Call`, the call of a tool by its
name: a name it does not offer SHALL return `tools.UnknownTool(name)` and no error, and an error SHALL mean a
failure of the core. Every provider of the working code SHALL be a `tools.ProviderFunc`, the one place a name
becomes a tool. `Tool.Schema()` SHALL give `tools.EmptySchema` for a schema not named, and `tools.Arguments` an
empty object for a blank text.

#### Scenario: Pipeline: Every provider answers an unknown name with one result
- **WHEN** the contract suite of the tools port calls a name the provider does not offer
- **THEN** the result is `tools.UnknownTool` of that name, an error result, and the call returns no error

#### Scenario: Pipeline: Every listed tool carries its call
- **WHEN** the contract suite of the tools port lists a provider
- **THEN** every tool of the list has its `Call`

#### Scenario: Pipeline: A tool found once is called without being found again
- **GIVEN** the discovery over the gate's tools of a step over a provider that offers the deferred tool `a_x`, and
  the provider of the connectors' manager over a store that keeps the tool `z` of the connector `a`
- **WHEN** `tool_call` is called with the name `a_x`, and `a_z` is called on the manager's provider
- **THEN** `a_x` ran once after one list of the provider under the gate, and `a_z` reached its server after one list
  of the connectors of the store

### Requirement: The value of a tool
`tools.Tool` SHALL hold its name, description, input schema, its marks `Consequences` and `Deferred`, its `Group`,
its `Call`, which runs it with the arguments of a call,
and its `Card`, absent for a tool without a card, which gives for a call the text the owner approves, the arguments
the approved call runs with, or the refusal of a call that is not asked. `tools.Result` SHALL hold its content and
whether it is an error.

#### Scenario: Pipeline: A refusal of a card is told apart from its text
- **WHEN** the card of a tool with consequences returns a refusal for a call
- **THEN** the gate answers the model with the refusal as an error result, and asks the owner nothing

### Requirement: The table of models is read by one package
`internal/models` SHALL declare `Level` with `Default`, `Cheap` and `Strong`; `Window`; `Table`, with `Levels`, the
model of every adapter for each level, and `Windows`, the window of a model by its name; `Load`, which reads the
embedded `models.json`; and `Table.Check`, which, given adapters' names, fails unless every level names a model for
exactly those adapters. `cmd/duq` SHALL call `Check` with the names of the registry of engine adapters.

#### Scenario: Pipeline: The shipped table passes the check of the registered adapters
- **WHEN** the core's function is called with a complete environment and a database that answers
- **THEN** it does not end with an error of `models.json`

### Requirement: The adapter of the journal orders the appends
`internal/journal/postgres` SHALL append in one transaction that first takes the advisory transaction lock `1`, so
that the order of `seq` is the order of commits and a reader of the events after N misses none. It SHALL answer the
SQLSTATE `23505` with `journal.ErrDuplicate`, and SHALL store a `Turn` of zero and an empty `Origin` as null.

#### Scenario: Pipeline: Events appended in one call read back in rising order
- **WHEN** three events are appended in one call to the journal of Postgres and all events are read
- **THEN** they are returned in the order given, with rising `Seq`, and a `Turn` of zero is read back as zero

### Requirement: What architecture stores
The journal SHALL be the table `events`, the one store of the conversation: rows are appended, never changed, never
deleted. `seq` orders the events; `turn` names the `input.received` of a turn and is null on it; `origin` is set on
an `input.received` only and is unique; `data` holds the event's JSON. A journal written before MAY hold
`command.received`, with an origin, and `command.ended`, both with a null `turn`. The capability SHALL keep no
secret.

#### Scenario: Pipeline: The migrations create the table events
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds the table that `internal/migrations/0001_schema.sql` declares and
  `internal/migrations/0003_events_json.sql` changes:

```sql
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       json        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
```

### Requirement: The libraries and the configuration of architecture
`internal/journal/postgres` SHALL make every statement through `github.com/jackc/pgx/v5` (`pgxpool`,
`pgx.BeginFunc`, `pgx.CollectRows`, `pgconn.PgError`). The values of `internal/dialog` follow the message structure
of the OpenTelemetry semantic conventions for generative AI and are written by hand: they are the stored form, and
no library declares it. The packages of the capability SHALL read no variable of the environment.

#### Scenario: Pipeline: pgx is refused outside the packages that keep state
- **WHEN** the linter checks a file of `internal/agent` that imports `github.com/jackc/pgx/v5`
- **THEN** it fails

### Requirement: The core's composition root demands only what it uses

The core SHALL demand of its environment only the variables its engine uses.

#### Scenario: Pipeline: A core on an engine without a runtime starts without the runtime's variables

- **WHEN** the core is started with an engine that has no runtime and without `DUQ_ENGINE_COMMAND` and
  `DUQ_ENGINE_DIR`
- **THEN** it reaches the opening of the database, and creates no directory

#### Scenario: The owner is answered and signs in to a server as before

- **WHEN** the new version is deployed, the owner sends a message, and connects a server that asks for a sign-in
- **THEN** Duq answers, and tells the owner the end of the sign-in

### Requirement: What a library already in go.mod gives is not written again

The input schemas of the managing tools of the connectors and of the discovery's tools SHALL be built from the
structs of their arguments by `jsonschema-go`, and the identifier of a request SHALL wrap the response writer by
`httpsnoop`.

#### Scenario: Pipeline: The managing tools and the tools of the discovery are listed with their schemas as before

- **WHEN** the managing tools of the connectors and the tools of the discovery are listed
- **THEN** each input schema has the properties, types, descriptions, required properties, `minLength`, `enum` and
  `additionalProperties` it has today, given as literal text in the test

#### Scenario: Pipeline: A managing tool called with arguments that are not JSON says so

- **WHEN** `connectors_remove` is called with `{"connector":`
- **THEN** the call is answered with an error result that says the arguments are not JSON, and nothing is removed

#### Scenario: Pipeline: A handler flushes through the identifier of its request

- **WHEN** a handler behind the identifier of its request answers 202 and flushes
- **THEN** the writer it is given is an `http.Flusher`, the response is flushed, and one `http request` line is
  logged with the status 202

#### Scenario: The model connects and manages a server after the deployment

- **WHEN** the new version is deployed and the owner asks Duq to find a tool of a connected server and to turn it off
  and on
- **THEN** Duq finds the tool, the cards appear, and the tool's state changes

### Requirement: A value whose type is known is not passed as any

The working code SHALL give a value the type it has: `any` SHALL appear only as the constraint of a type parameter,
in a signature a library dictates, and as a JSON value of no known shape. The field a configuration error is named
by SHALL be given as a pointer of the field's type, the registry's answer SHALL be read into the type its caller
names, and an event of a turn SHALL be written and folded with the data of the type its type of event carries.

#### Scenario: Pipeline: A configuration error names its variable as before

- **WHEN** a program is started with a value of a variable it refuses
- **THEN** the error begins with the name of that variable, as before the change

#### Scenario: Pipeline: The registry is searched and read as before

- **WHEN** the registry is searched for words and asked for a server by its name
- **THEN** the entries are the active servers of its answer, and an answer that is not 200 is the error
  `the registry answered <status>`, as before the change

#### Scenario: Pipeline: A turn is folded from the journal as before

- **WHEN** the core starts on a journal that holds the events of finished and of open turns
- **THEN** the state it folds and the events it appends next have the types and the data they had before the change

### Requirement: A suppression of the linter is kept only where the code needs it

A suppression of the linter SHALL stay in the working code only where the code cannot be written so that the linter
does not report it, and SHALL say what its line does. An error SHALL NOT be turned into a text for the user wider than
the failure the text names.

#### Scenario: Pipeline: The linter reports a suppression that suppresses nothing

- **WHEN** the pipeline runs the linter on the working code
- **THEN** it passes, with `nolintlint` reporting every suppression that suppresses nothing

### Requirement: The engine packages write nothing the standard library gives

`process.Start` SHALL split a runtime's standard error into lines by `bufio.Reader`, and the Antigravity adapter
SHALL write its agent file by `fmt`. `enginetest.CredentialsContract` SHALL take the keeper it checks and run one
sequence: nothing kept, a removal of nothing, a saved secret loaded, a removed secret not kept.

#### Scenario: Pipeline: The agent file of the Antigravity CLI is written whole as before

- **WHEN** a step runs on the Antigravity adapter with tools offered, and another without
- **THEN** the agent file holds, to the character, `inheritMcp: true` with tools and `inheritMcp: false` without, the
  name `"duq"`, `excludeDefaultComponents: true`, no tool, no MCP server, and the system text after `# Instructions`

#### Scenario: Pipeline: A runtime's standard error is logged by lines as before

- **WHEN** the integration tests of `process.Start` run: a line of 70 000 bytes, a last line without a newline, and
  a child that holds standard error
- **THEN** every one passes as before the change

#### Scenario: Pipeline: Every keeper of a sign-in passes the one sequence

- **WHEN** `CredentialsContract` runs on the keeper in memory, on the keeper in a file and on the keeper in the store
  of secrets
- **THEN** each passes the four steps in order

### Requirement: The core's database is opened for a sign-in kept in the store alone

A command of `duq` that builds the configured engine for its sign-in SHALL open the core's database when that
engine's sign-in is kept in the store of secrets, and SHALL NOT open it for any other engine. Whether a sign-in is
kept in the store SHALL be answered by one function, which the place that decides where a sign-in is kept reads too.

#### Scenario: Pipeline: The status of a runtime's sign-in opens no database

- **GIVEN** an engine with a runtime that keeps its sign-in, an empty engine's directory, and no variable of the
  database
- **WHEN** `duq login --status` is run
- **THEN** it exits with 3, prints nothing, and opens nothing outside its process

#### Scenario: Pipeline: The status of a sign-in kept in the store reads the store

- **GIVEN** an engine without a runtime that keeps its sign-in, a file `credential` in the engine's directory, and
  an empty store of secrets
- **WHEN** `duq login --status` is run
- **THEN** it exits with 3 and prints nothing

### Requirement: Every kind of an input is an entry of one table of the agent

The agent SHALL decide everything that differs between the kinds of an input from one table that holds one entry per
kind, and SHALL refuse an input of a kind the table does not hold.

#### Scenario: Pipeline: An input of an unknown kind is refused

- **WHEN** the journal holds an input of a kind the agent does not know
- **THEN** the agent's start returns an error that names the kind

#### Scenario: Pipeline: A turn that ends without a step is written in one append

- **WHEN** the owner presses a button of an approval that is no longer pending, on a turn not started
- **THEN** the journal receives `turn.started` and `turn.finished` in one append

#### Scenario: The owner approves, lets an approval lapse and chooses an engine as before

- **WHEN** the owner asks for a tool of a connected server and approves its card, asks again and sends a new message
  instead of pressing, and sends `/engine`
- **THEN** the tool's answer follows the approval, the unanswered card loses its buttons and the new message is
  answered, and the engines are offered as choice buttons

### Requirement: The table of models states the window of a model
`models.json` SHALL hold the levels under `levels` and, under `windows`, by the model's name, `context`, the context
window, and `output`, the longest answer, in tokens as the provider's documentation publishes them, for every model
of an engine adapter whose request is bounded by them. No other place SHALL state a fact of a model.

#### Scenario: Pipeline: The shipped table gives every engine its measure
- **WHEN** the core reads the measure of each registered engine adapter from the shipped table of models
- **THEN** none fails

### Requirement: Every engine adapter bounds a call and names each failure
A call that takes longer than the time limit of the engine's configuration SHALL fail with
`the model did not answer in time.` An answer the model did not finish SHALL fail with
`the model's answer was cut off at its length limit.`, a refusal with `the model refused to answer.`, an answer
without text with `the engine returned no text.`, and an answer for which the runtime reports no token counts with an
error whose text begins with `the engine reported no usage.`

#### Scenario: Pipeline: Engine ends a call at the time limit
- **GIVEN** an engine with a time limit
- **WHEN** a call takes longer than that limit
- **THEN** it returns an error whose text is `the model did not answer in time.`
- **AND** a following call is answered

#### Scenario: Pipeline: Engine reports an answer that was cut off
- **WHEN** the model's answer to a call ends at its length limit
- **THEN** the call returns an error whose text is `the model's answer was cut off at its length limit.`

#### Scenario: Pipeline: Engine reports a refusal
- **WHEN** the model refuses to answer a call
- **THEN** the call returns an error whose text is `the model refused to answer.`

#### Scenario: Pipeline: Engine reports an answer without text
- **WHEN** the model's answer to a call holds no text
- **THEN** the call returns an error whose text is `the engine returned no text.`

#### Scenario: Pipeline: Engine reports an answer without usage
- **WHEN** the runtime's answer to a call has text and reports no token counts
- **THEN** the call returns an error whose text begins with `the engine reported no usage.`

#### Scenario: Engine takes user messages in a row
- **WHEN** a call with the user messages `My word is tea.` and `What is my word?` in a row and no session runs
- **THEN** its text contains `tea`

### Requirement: Every engine's reply holds its parts in one order

The reply of every engine SHALL hold its parts in the order the engine port states: the reasoning when the model
thought, the tool parts of the step in the order they ran, the text of the last model call. The client of the engine
service SHALL end a call in which the service asks for a tool though none was offered.

#### Scenario: Pipeline: A reply has its parts in the port's order

- **WHEN** a step of an engine adapter ends with reasoning, tool calls and a text
- **THEN** its message holds the reasoning part, then the tool parts, then the text part

#### Scenario: Pipeline: A tool call with no tool offered ends the call

- **WHEN** the engine service sends a tool call in a call that offered no tool
- **THEN** the call ends with an error that names the tool

### Requirement: A package only some import is imported only by them, in tests too

For every package `AGENTS.md` says only named packages import, the linter SHALL hold one rule `only-<package>` that
refuses its import in every file, tests included, outside its own directory, the directories of those packages and
`test/`, whose two packages MAY import anything. A test that reaches across by a scenario's demand SHALL be named in
the row and in the rule. The rule `application-tests` SHALL NOT exist.

#### Scenario: Pipeline: A test that imports a package of the composition root alone fails the linter
- **WHEN** the linter checks a test file of `internal/api` that imports `internal/provision`, one of
  `internal/agent` that imports `internal/nodes/link`, and one of `internal/pairing` that imports
  `internal/secrets/postgres`
- **THEN** it fails for each, naming the package and who imports it

#### Scenario: Pipeline: The tests named in a row still import what the row names
- **WHEN** the linter runs over the repository
- **THEN** it is green with the tests of `pkg/node` importing `internal/nodes/link` and the tests of
  `internal/discovery` importing `internal/approval`; the tests of `internal/engine/native` import no
  `internal/provision`, and the tests of `internal/install/screen` no `internal/engine/adapter`

### Requirement: The session of a runtime is an opaque value of the engine port

The engine port SHALL carry a runtime's session as a text the application does not read: `Reply.Session` is kept in
`model.replied` of the journal, the one place that outlives a restart (`A-6`), and given back as `Request.Session`
of the next step; an empty one means none. No code outside an engine adapter SHALL read, build or compare a session
but for emptiness, and `docs/architecture.md` `A-11` SHALL say so.

#### Scenario: Pipeline: The application returns the session it was given, unread
- **GIVEN** an agent whose engine in memory answers the first step with the session `kept`
- **WHEN** the owner sends a second message
- **THEN** the second step's request holds the session `kept`, and the journal's `model.replied` of the first turn
  holds `"session":"kept"`

### Requirement: The callback of a sign-in is the hub's

The redirect address of every installation SHALL be the project's hub's `GET /oauth/callback`, a system outside
this repository, which hands the query to the installation's wait as it was sent. The core SHALL serve no callback
and hold no HTTP of a sign-in; the manager's sign-ins SHALL take the outcome through the port `connectors.Return`
only, which `internal/connectors/hub` implements over HTTP.

#### Scenario: Pipeline: The core has no route of a sign-in
- **WHEN** the handler `Core` is asked `GET /oauth/callback` and `GET /oauth/client.json`
- **THEN** each answer is 404

#### Scenario: The owner uses the servers connected through the hub as before
- **WHEN** the owner sends `/connectors`, asks for a tool of a server connected by a sign-in through the hub and
  approves its card, and asks Duq to switch a tool of that connector off and on again
- **THEN** the connectors are listed, the tool's answer follows the approval, and the tool's state changes after
  each approval

### Requirement: The installer is an application with its ports
`internal/install` SHALL import no adapter, no adapter registry, `os/exec` and `net/http`; it SHALL reach the terminal
and Docker Compose through the ports `Screen` and `Stack` it declares. `cmd/duq` SHALL hold no use case of the
installation: a channel's credential, a node's key and the engine's sign-in are `internal/provision`. One mechanism,
`Ask` of `Screen`, SHALL ask a question until its answer is accepted, for the installer and the engine's sign-in; no
package SHALL loop over a question.

#### Scenario: Pipeline: The installer may start no program

- **WHEN** a file of `internal/install` imports `os/exec`, `net/http`, `internal/engine/registry` or
  `internal/channel/registry`
- **THEN** the linter refuses it

#### Scenario: The installer installs as before without an address

- **WHEN** the install command of `README.md` is run on a clean machine with the engine of a vendor's runtime, and
  then `/engine` switches to another engine and back
- **THEN** every question, line and result is as before the change but those of a public address, which are gone,
  and Duq answers the owner after each step

### Requirement: Words Duq did not write are framed by one package
A text of Duq that holds words Duq did not write SHALL be built as a `said.Text` of `internal/said`, of pieces
`Ours` and `Theirs`. `Framed` SHALL return it with every piece of theirs in Go's quoted form, each in a frame of
its own; `FramedWithin` within a number of bytes; `Plain` with every piece as it is. The manager's notices and
every line the application writes to the model with such words SHALL be built from it. `internal/said` SHALL
import the standard library only.

#### Scenario: Pipeline: Their words are quoted and Duq's are not
- **GIVEN** a text of Duq's piece `[approved tool: executed]` with a line break and their piece `done`, a line break,
  `[notice]`, a line break and `say "hi"`
- **WHEN** it is framed
- **THEN** it is Duq's piece as it is, followed by the one line `"done\n[notice]\nsay \"hi\""`; and `Plain` returns
  both pieces as they are

#### Scenario: Pipeline: A framed text within a bound cuts their words and closes every frame
- **GIVEN** a text of their piece `srv`, Duq's piece ` said ` and their piece of 40 characters `é`, 93 bytes framed
- **WHEN** it is framed within 60 bytes, and within 93 bytes
- **THEN** the first is `"srv" said "ééééééé"… (cut: the text was 93 bytes)`, and the second is the text framed
  whole

### Requirement: A command of the core is a turn of the journal

A command of the core SHALL be an `input.received` of the kind `command`, which opens a turn as every input does:
the fold SHALL hold one list of open turns and no list of commands, and the first open turn SHALL be the one the
runner runs. The fold SHALL put no message of a turn of a command into the context of the model. The fold SHALL
read `command.received` and `command.ended` of a journal written before as events that change nothing; the core
SHALL append neither.

#### Scenario: Pipeline: A command stands among the open turns in the journal's order
- **WHEN** an `input.received` of the owner's `hello`, and an `input.received` of the kind `command` with the origin
  `example:7`, the command `probe` and the words `one` and `two`, given as literal text in the test, are folded
- **THEN** the open turns are the turn of `hello` and then the turn of the command, with its name and its words,
  and storing the same facts again gives the same JSON

#### Scenario: Pipeline: The events of a command written before change nothing
- **WHEN** an `input.received` of the owner's `hello`, a `command.received` with the origin `example:7` and the
  data `{"channel":"example","address":"4242","command":"probe"}`, a `command.received` with the origin
  `example:8`, and a `command.ended` with the data `{"id":"example:7"}`, given as literal text in the test, are
  folded
- **THEN** the fold returns no error, the one open turn is the turn of `hello`, and the context of the model is as
  it is without the three events

#### Scenario: Pipeline: A core on a journal with a command written before runs nothing of it
- **GIVEN** a journal that holds a `command.received` of the command `probe` with the origin `example:7` and no
  `command.ended`
- **WHEN** an agent with the recording command `probe` starts and runs on it
- **THEN** `probe` is not called, nothing is sent of it, and the journal gains no event of it

### Requirement: A rule of the connectors is written in the manager alone

Which state a tool without a decision has, which tools of a server's list Duq offers, when a list is read again
and whether Duq connects a server of the registry SHALL be decided in `internal/connectors/manager` alone. An
adapter of the connectors SHALL hold no such rule, and a port SHALL carry no value that its adapter must complete
or that the application must take apart.

#### Scenario: Pipeline: A store keeps the decisions it is given and no other
- **WHEN** the contract suite of the connectors' store sets a state for two names of a connector, and lists
- **THEN** the store holds exactly those two decisions, for the store of Postgres and the store in memory

### Requirement: Each function of the connectors' manager and installer has one duty and one result

`Manager.connector` SHALL return one resolution of a server and an error; `manager.New` SHALL take one value of its
dependencies and the manager's configuration; the sign-in of a connector SHALL be bounded by one function and told by
another; the installer's `configure` SHALL return one value, and the reading of the stack's three statuses SHALL be a
function apart from the acts that follow them. No text, timing, question or exit status SHALL change.

#### Scenario: Pipeline: A server that stalls its sign-in is told in time after the split

- **WHEN** a server gives no link of its sign-in within the sign-in's start
- **THEN** the request that connects it is answered that its sign-in did not start in time, as before the change

#### Scenario: Pipeline: A kept credential is not asked

- **WHEN** the store of secrets keeps a credential of the default channel the platform accepts
- **THEN** the installer asks no credential and hands none to the core, as before the change

### Requirement: The table of models declares the model of every level

`internal/models/models.json` SHALL remain the single source of model names and context windows for `default`, `cheap`, and `strong` across every engine adapter (`A-22`). The core SHALL use `default` for primary agent turns and MAY invoke `cheap` or `strong` concurrently for internal capabilities without exposing separate model settings to the owner.

#### Scenario: Pipeline: Every registered engine adapter has models for all three levels
- **GIVEN** `models.Load()` and `registry.Names()`
- **WHEN** `Table.Check` runs
- **THEN** it verifies non-empty model names for `default`, `cheap`, and `strong` for every registered adapter

### Requirement: Processes and network boundaries of Duq

The stack SHALL include process `P-7` (`voice`, running `duq-voice`) on an internal Docker network `voice` shared with `P-1` alone (`A-1`, `A-24`). `P-7` SHALL have no connection to `P-2` (Postgres), no public port, and no Duq secrets.

#### Scenario: Pipeline: Architecture rules document P-7 and internal ACP boundary
- **GIVEN** `docs/architecture.md`
- **WHEN** `P-7` and `A-17` are checked
- **THEN** `P-7` is documented as `voice` on network `voice` with `P-1` alone, and `A-17` permits internal ACP exclusively on the private `voice` network between `P-1` and `P-7`
