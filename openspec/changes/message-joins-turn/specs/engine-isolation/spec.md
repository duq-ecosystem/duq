## ADDED Requirements

### Requirement: The Antigravity engine sends the messages of a running step as later prompts
The adapter SHALL send each message of `Request.Joining` as one more `session/prompt`, one at a time, once the model works.
The answer of a replaced prompt SHALL end nothing, whatever its stop reason
or usage; that of the last prompt SHALL end the step. A later prompt that fails while the one before it is open was not
read: it SHALL NOT be counted, and no more SHALL be sent in the step. A runtime of a version before 1.5.31, or of none
it names, SHALL be sent none.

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

## MODIFIED Requirements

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

### Requirement: The service EngineService of the package duq.engine.v2
`proto/duq/engine/v2/engine.proto` SHALL declare `EngineService` with its one RPC `Run`, one step: a stream of
`RunRequest`, each `RunStart` (system, summary, messages, session, tools), `ToolResult` or the joining `Message`, to a
stream of `RunResponse`, each the watched `Message`, `ToolCall`, `Reply` or `Failure`, its text alone. The server SHALL give the engine the joining messages in their order, and SHALL take a tool's
result also while the engine takes no message.

#### Scenario: Pipeline: A provider that lists no tool offers none to the served engine
- **GIVEN** an engine served over gRPC, and a request whose provider lists no tool
- **WHEN** a step is called through the client
- **THEN** the served engine's request has no provider

#### Scenario: Pipeline: A message and a tool's result cross the service together
- **GIVEN** an engine served over gRPC whose step calls a tool
- **WHEN** messages arrive while the tool runs, and the engine takes them after the tool's result
- **THEN** the engine is given the result and every message whole and in order, and the client's reply says how many the
  model read
