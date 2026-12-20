## ADDED Requirements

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

### Requirement: An unexpected frame ends a node's link

The core SHALL end the stream of a node that sends a result of an unknown kind or for a request the core did not
make, and the node SHALL end its stream when the core sends a frame of an unknown kind. Each SHALL report the frame
as an error.

#### Scenario: Pipeline: The core ends the stream on a result nobody asked for

- **WHEN** a node sends a result whose request identifier the core did not send
- **THEN** the stream ends with an error that names the identifier

#### Scenario: Pipeline: The node ends the stream on an unknown frame

- **WHEN** the core sends the node a frame of a kind the node does not know
- **THEN** the node's stream ends with an error

## MODIFIED Requirements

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
- **THEN** no command runs, and the owner receives an answer or
  `Turn failed: the model tried to use a tool Duq did not offer.`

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

### Requirement: Every engine adapter keeps one contract
Every engine adapter SHALL answer from the request's context: without a session, with a kept or lost session, and in a
new engine instance. It SHALL give the runtime the request's system text and `Request.Tools` (none when nil or empty),
disable and reject every built-in runtime tool, forward calls to `Request.Tools` through `Request.Tools.Call`, and
answer the next call after a failure or runtime exit.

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
- **THEN** the call rejects it, and when it ends without text returns an error whose text is
  `the model tried to use a tool Duq did not offer.`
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
