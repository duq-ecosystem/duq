## ADDED Requirements

### Requirement: A step takes the messages that arrive while it runs
An engine SHALL give the model a message of `Joining` at the next model call that can hold it, SHALL NOT wait for one, and
SHALL NOT count one it received and the model did not read. The engine `native` SHALL receive them before each completion
after the first, and when a completion ends with `stop`, where a message there is makes it ask for another completion.

#### Scenario: Pipeline: A message that comes while a tool runs is read by the next model call
- **WHEN** a message arrives on `Joining` while a tool of the step runs
- **THEN** the next model call holds the tool's result and then the message, the reply holds one text, and `Joined` is 1

#### Scenario: Pipeline: Two messages in one step are both read
- **WHEN** a message arrives while a tool of the step runs, and another while the next one does
- **THEN** the model reads both in their order, and `Joined` is 2

#### Scenario: Pipeline: A step without a message does not wait for one
- **GIVEN** a request whose `Joining` stays open and gives nothing
- **WHEN** a step runs
- **THEN** it ends as without `Joining`, and `Joined` is 0

#### Scenario: Pipeline: A step that fails after it took a message leaves a working engine
- **WHEN** a step fails after the model read a message
- **THEN** it returns the error, and the next step is answered

#### Scenario: Pipeline: A step whose caller stops it while a message arrives leaves nothing running
- **WHEN** the context of a step ends while a message is passed on
- **THEN** the step returns the context's error, and no goroutine of it is left

## MODIFIED Requirements

### Requirement: The request and the reply of a step
`engine.Request` SHALL carry the system text, the summary, the messages, the session, the watcher of the model's
message so far, the step's tools, and `Joining`, the messages that arrive while the step runs; `engine.Reply` SHALL carry
the model's message, the usage of the step's last model call, the session, and `Joined`, how many of the messages of
`Joining`, from the first on, the model read before it ended the step. `engine.Message` SHALL be the one builder of the
model's message: reasoning, the tool parts of the step in the order they ran, the text.

#### Scenario: Pipeline: The one builder of the model's message orders its parts
- **WHEN** `engine.Message` is given a reasoning, two tool parts and a text
- **THEN** the message has the role assistant and the parts reasoning, call, response, text, in this order

### Requirement: The reply's text is what the model wrote after its last tool call
The text part of a reply SHALL be the text of the step's last model call. Text the model wrote before a tool call
SHALL be in no part of the reply, and a report to `Request.Watch` after that call SHALL NOT hold it
(`live-answer`). An answer the model ended and then went on after, because a message of `Joining` came, is complete and
SHALL be kept: the text is then the answers in their order, one empty line between them. Every engine SHALL keep this the
same way.

#### Scenario: Pipeline: Text written before a tool call is not in the reply
- **GIVEN** an engine whose model writes `Let me look.`, calls the offered tool `read_note`, and then writes `Done.`
- **WHEN** a step runs with a watcher
- **THEN** the reply's parts are the call, its response and the text `Done.`, and the last report holds the text
  `Done.`

#### Scenario: An answer after a tool holds only the answer
- **GIVEN** the production installation on each engine in turn, with a connected server
- **WHEN** the owner asks Duq to list the connected servers and say `ready` after the list
- **THEN** the final message the owner receives is the text of that turn's `model.replied`, and it holds nothing
  the draft showed before the tool ran

#### Scenario: Pipeline: An answer that a message continues is kept
- **GIVEN** an engine whose model writes the answer `A`
- **WHEN** a message arrives while it writes, and the model then writes `B`
- **THEN** the text of the reply is `A`, an empty line and `B`, `Joined` is 1, the usage is of the last model call, and
  the step after it gets its own answer

### Requirement: One suite holds the contract of every engine
`enginetest.Contract` SHALL be the one suite of the contract of `engine.Engine`: an answer, a tool call with its
parts in order, text around a tool call, the usage of several model calls, a tool that was not offered, an answer
without usage, an error of `Request.Tools.Call`, which fails the step, and the messages of `Joining`. The adapters `native`, `claude` and
`antigravity`, `remote.Client` and the engine in memory SHALL each run it, given a script of what the model does.

#### Scenario: Pipeline: Every implementation of the engine port passes the one suite
- **WHEN** the unit tests run
- **THEN** `enginetest.Contract` runs in the tests of `internal/engine/native`, `internal/engine/claude`,
  `internal/engine/antigravity`, `internal/engine/remote` and `internal/engine/enginetest`, and every case passes
  in each
