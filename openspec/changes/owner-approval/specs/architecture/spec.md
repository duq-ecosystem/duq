## MODIFIED Requirements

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
The runtime SHALL get Duq's system text in place of its own, Duq's tools from the request when offered, and none of the
runtime's built-in tools.

#### Scenario: Model is told the system text
- **WHEN** the owner sends `What is your name? Answer in one word.`
- **THEN** the answer contains `Duq`

#### Scenario: Model is offered no tools
- **WHEN** the owner asks Duq to run a command on its machine and no tool provider offers a command tool
- **THEN** no command runs, and the owner receives an answer or
  `Turn failed: the model tried to use a tool; tools are not available yet.`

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
  `the model tried to use a tool; tools are not available yet.`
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
