## REMOVED Requirements

### Requirement: The native engine calls a model by API
**Reason**: It summed the usage of every completion of a step, so the size of the context after a turn with tools was
counted several times over (`context-compaction` reads it off the usage of the latest `model.replied`), and it failed
a step whose model called a tool when none was offered.
**Migration**: `The native engine calls a model by its provider's API` and the contract of a step below.

## ADDED Requirements

### Requirement: The native engine calls a model by its provider's API
The `native` adapter SHALL call `POST <URL>/chat/completions` with the bearer key, the model, the system text, the
summary, the messages and the function definitions of `Request.Tools`. On `tool_calls` it SHALL run the calls in
order, append the exchange and call again, until `stop`. The reply SHALL hold the tool parts of the step, the text
of the last completion and the usage of the last completion.

#### Scenario: Core answers through the native engine
- **GIVEN** a running core with the engine `native`, signed in with a key the provider accepts
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the model's answer
- **AND** the data of `model.replied` holds the token counts the provider reported and an empty session

#### Scenario: Native engine names the model of the configuration
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends a message
- **THEN** the request to the provider names the model `models.json` names for the level `default` of `native`

### Requirement: The native engine leaves an answer without text to the application
The `native` adapter SHALL return an answer that ended with `stop` as its reply, also when it holds no text: whether
that fails the turn is the application's rule (`engine-isolation`). A stream that reaches `data: [DONE]` and names
no finish reason SHALL fail the step with `the model provider's stream ended early.`

#### Scenario: Pipeline: A native answer of stop without text is a reply
- **GIVEN** the `native` engine with a transport whose stream ends with the finish reason `stop`, no content, a usage
  and `[DONE]`
- **WHEN** a step runs
- **THEN** it returns a reply without a text part and with that usage, and no error

#### Scenario: Pipeline: A native stream without a finish reason ended early
- **GIVEN** the `native` engine with a transport whose stream holds a usage and `[DONE]` and no choice
- **WHEN** a step runs
- **THEN** it fails with `the model provider's stream ended early.`

### Requirement: The reply's text is what the model wrote after its last tool call
The text part of a reply SHALL be the text of the step's last model call. Text the model wrote before a tool call
SHALL be in no part of the reply, and a report to `Request.Watch` after that call SHALL NOT hold it
(`live-answer`). Every engine SHALL keep this the same way.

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

### Requirement: The usage of a step is that of its last model call
`Reply.Usage` SHALL be the token counts of the last model call of the step, its input tokens holding its cache reads
and writes, so that the input and output tokens together are the size of the context after the step. A step with
several model calls SHALL NOT add their counts.

#### Scenario: Pipeline: A step with two model calls reports the second call's usage
- **GIVEN** an engine whose model calls the offered tool `read_note` in a call of the usage `(100, 20, cached 50)`
  and answers `Done.` in a call of the usage `(140, 10, cached 100)`
- **WHEN** a step runs
- **THEN** the reply's usage is `(140, 10, cached 100)`

#### Scenario: The context's size after a turn with a tool is the size of its last call
- **GIVEN** the production installation on each engine in turn, with a connected server
- **WHEN** the owner asks Duq to list the connected servers, and then sends `hello`
- **THEN** the `input_tokens` of the first turn's `model.replied` are below the `input_tokens` of the second turn's

### Requirement: A step whose runtime reports no usage fails
A step whose runtime or provider reported no token counts for its last model call SHALL fail with an error whose
text begins with `the engine reported no usage.`; an adapter whose runtime said why SHALL add the runtime's words
after it. No adapter SHALL return a reply without usage or name this failure otherwise.

#### Scenario: Pipeline: An answer without usage fails the step on every engine
- **GIVEN** an engine whose model answers `pong` and whose runtime reports no usage
- **WHEN** a step runs
- **THEN** it fails with an error whose text begins with `the engine reported no usage.`

### Requirement: A tool the request does not offer is refused to the model
When the model calls a tool `Request.Tools` does not list, or any tool when `Request.Tools` is nil, no tool SHALL
run and the step SHALL NOT fail by it: the model SHALL be answered that the tool is unknown or not allowed, and the
step SHALL go on to the model's next answer. The reply SHALL hold no tool part of that call.

#### Scenario: Pipeline: A call of a tool that was not offered does not fail the step
- **GIVEN** an engine whose model calls `delete_note` and then answers `I cannot.`, and a request that offers
  `read_note` alone
- **WHEN** a step runs
- **THEN** `read_note` is not called, and the step returns a reply whose only part is the text `I cannot.`

#### Scenario: Pipeline: The native engine tells the model the tool is unknown
- **GIVEN** the `native` engine with a transport whose first stream calls `delete_note` and whose second answers
  `I cannot.`, and a request that offers no tool
- **WHEN** a step runs
- **THEN** the second request carries the tool message `[tool error]`, a line break and `unknown tool "delete_note"`,
  and the step returns the reply `I cannot.`

### Requirement: One suite holds the contract of every engine
`enginetest.Contract` SHALL be the one suite of the contract of `engine.Engine`: an answer, a tool call with its
parts in order, text around a tool call, the usage of several model calls, a tool that was not offered, an answer
without usage, and an error of `Request.Tools.Call`, which fails the step. The adapters `native`, `claude` and
`antigravity`, `remote.Client` and the engine in memory SHALL each run it, given a script of what the model does.

#### Scenario: Pipeline: Every implementation of the engine port passes the one suite
- **WHEN** the unit tests run
- **THEN** `enginetest.Contract` runs in the tests of `internal/engine/native`, `internal/engine/claude`,
  `internal/engine/antigravity`, `internal/engine/remote` and `internal/engine/enginetest`, and every case passes
  in each

### Requirement: The package internal/engine/step is what every adapter shares of a step
`internal/engine/step` SHALL hold `Timed`, the bound of a step, and `Written`, what the model has written so far in
a step: its reasoning, the text of its current model call, dropped at a tool call, and the report of both to the
watcher. It SHALL import the standard library, `internal/engine` and `internal/dialog`. Only `internal/engine/native`,
`claude`, `antigravity` and `process` SHALL import it.

#### Scenario: Pipeline: The text so far is dropped at a tool call
- **GIVEN** a `step.Written` with a watcher that was given the reasoning `Think` and the text `Let me look.`
- **WHEN** it is told of a tool call and then given the text `Done.`
- **THEN** the watcher's last message holds the reasoning `Think` and the text `Done.`, as the message it returns

#### Scenario: Pipeline: What every adapter shares of a step is imported by the adapters only
- **WHEN** a file outside `internal/engine/native`, `claude`, `antigravity` and `process` imports
  `internal/engine/step`
- **THEN** the linter fails the pipeline

## MODIFIED Requirements

### Requirement: engine-native is built of these packages
The capability SHALL be built of `internal/engine` (the port of a model call), `internal/engine/adapter` (what an
engine adapter declares), `internal/engine/registry` (the adapters by name), `internal/engine/step` (what every
adapter shares of a step), `internal/engine/native` (a model provider's adapter), `internal/credentials/store` (the
key in the store of secrets) and `internal/engine/enginetest` (the port's doubles and its contract), each with one
strict depguard rule in `.golangci.yaml`.

#### Scenario: Pipeline: The linter holds the import rules of engine-native
- **WHEN** the pipeline runs `golangci-lint run`
- **THEN** it passes, and an import added to one of these packages that its rule does not allow fails it

### Requirement: The package internal/engine/native is the adapter of a model provider
`internal/engine/native` SHALL hold the adapter `native`: one streamed chat completion per round of a step, its
own client of the provider's chat completion protocol, the conversion of a conversation into the protocol's messages,
and the key as its sign-in. It SHALL import the standard library, `internal/engine`, `internal/engine/adapter`,
`internal/engine/step`, `internal/dialog` and `internal/tools`, and nothing else. It SHALL start no program and
read no file and no variable.

#### Scenario: Pipeline: The native adapter imports no library of a provider
- **WHEN** a file of `internal/engine/native` imports a module outside the standard library and the packages its rule
  names
- **THEN** the linter fails the pipeline

### Requirement: The package internal/engine/enginetest holds the port's doubles
`internal/engine/enginetest` SHALL hold the recording engine with a step function, the engine in memory that plays
a script of the model by the port's contract, the suite `Contract`, the suite `CredentialsContract`, and the
in-memory `Credentials` and `Dialogue`. Only tests SHALL import it, and no test file SHALL declare another double of
`engine.Engine`, `adapter.Credentials` or `adapter.Dialogue`.

#### Scenario: Pipeline: The engine's doubles are imported by tests only
- **WHEN** a file that is not a test imports `internal/engine/enginetest`
- **THEN** the linter fails the pipeline

### Requirement: The port engine.Engine
`engine.Engine` SHALL offer `Step`, one step of a request, which SHALL end with its reply or an error, and `Close`,
which stops what the engine holds: its runtime or its connection. The caller never runs two steps at once and none
after `Close`. The port names, each as one sentence for the owner, `ErrSignedOut`, `ErrNoText`, `ErrCutOff`,
`ErrRefused`, `ErrTimeout`, `ErrNoUsage` and `ErrUnreachable`; an engine SHALL fail a step for such a reason with an
error whose text begins with that sentence.

#### Scenario: Pipeline: A step that outlasts its time limit is the timeout
- **GIVEN** an adapter with a time limit of one second on the fake clock, whose provider never answers
- **WHEN** a step runs and the second passes
- **THEN** it returns an error that is `engine.ErrTimeout` to `errors.Is`

### Requirement: The request and the reply of a step
`engine.Request` SHALL carry the system text, the summary, the messages, the session, the watcher of the model's
message so far and the step's tools; `engine.Reply` SHALL carry the model's message, the usage of the step's last
model call and the session. `engine.Message` SHALL be the one builder of the model's message: reasoning, the tool
parts of the step in the order they ran, the text of the last model call.

#### Scenario: Pipeline: The one builder of the model's message orders its parts
- **WHEN** `engine.Message` is given a reasoning, two tool parts and a text
- **THEN** the message has the role assistant and the parts reasoning, call, response, text, in this order
