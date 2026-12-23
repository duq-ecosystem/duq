## REMOVED Requirements

### Requirement: Every engine keeps one contract of a reply and of its errors
**Reason**: Its scenario `Pipeline: Every error of the port crosses the engine service` pins a kind of failure
carried over gRPC beside its text; nothing in the core reads the kind, and the owner is shown the text.
**Migration**: `Every engine's reply holds its parts in one order`; that a failure keeps its text over the service is
stated in `engine-isolation`.

### Requirement: Every engine adapter bounds a call and names its failures
**Reason**: Its scenarios of an answer nobody can cause on production are shown by the tests of the adapters, so their
titles start with `Pipeline:`; the requirement itself is unchanged.
**Migration**: `Every engine adapter bounds a call and names each failure`.

## ADDED Requirements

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

### Requirement: The engine port holds no logic of its adapters

The engine port package SHALL hold interfaces, values and their constructors. What the adapters share to bound a
step and to start a runtime SHALL be in packages only the adapters import. An engine adapter SHALL read nothing of
the machine's environment past its configuration.

#### Scenario: Pipeline: The shared code of the adapters is imported by the adapters only

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/step` anywhere but `internal/engine/native`,
  `internal/engine/claude`, `internal/engine/antigravity` and `internal/engine/process`, and an import of
  `internal/engine/process` anywhere but `internal/engine/claude` and `internal/engine/antigravity`

#### Scenario: The owner talks to Duq on the engine of a vendor's CLI as before

- **WHEN** the owner asks for a tool of a connected server, approves its card, and then sends `/engine`
- **THEN** the tool's answer follows the approval, and the engines are offered as choices
