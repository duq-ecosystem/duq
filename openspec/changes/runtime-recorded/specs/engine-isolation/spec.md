## ADDED Requirements

### Requirement: The tests of the Antigravity adapter replay recordings of the runtime
The files `internal/engine/antigravity/testdata/<case>.jsonl` SHALL hold what the adapter and the Antigravity CLI
wrote to each other on production: a first line naming the runtime's version, then each message in order, its
direction marked, with no address, account, token or path of the machine. A test of the adapter whose stream a
recording holds SHALL answer the adapter with the recording and with no stream written by hand.

#### Scenario: Pipeline: A recorded answer of the Antigravity runtime is the reply
- **GIVEN** the recordings `answer`, of a prompt in a new session, and `load`, of a prompt in a session a new process
  of the runtime loads
- **WHEN** a step runs on each, without a session and in the session `a475c888-121f-4d1b-aa70-515a235c0ef1`
- **THEN** the replies are `ready` in the session `d65dcf9f-fb00-4872-ad00-f3e7d6359d40` and `Paris` in the session of
  the step, and the adapter prompted the first with the history and the last message and the second with the last
  message alone

#### Scenario: Pipeline: A recorded session the runtime lost is built from the context
- **GIVEN** the recording `lost`, in which the runtime answers `session/load` with the error -32002
  `Session not found: d65dcf9f-fb00-4872-ad00-f3e7d6359d40`
- **WHEN** a step runs in the session `d65dcf9f-fb00-4872-ad00-f3e7d6359d40`
- **THEN** the adapter opens a new session and prompts it with the history and the last message, and the reply is
  the thought and the text `again` in the session `56cfe48e-2f36-4751-bca1-9dbe8121751a`

#### Scenario: Pipeline: A recorded tool call of the Antigravity runtime is allowed and counted apart from the call after it
- **GIVEN** the recording `tool`, in which the runtime asks permission for `mcp_duq_connectors_list`, calls
  `connectors_list` through the bridge with the arguments `{}`, and reports the usage
  `{"inputTokens":2449,"outputTokens":66,"cachedReadTokens":46942}` after the first model call and
  `{"inputTokens":4665,"outputTokens":191,"cachedReadTokens":94284}` after the second and in its answer
- **WHEN** a step that offers `connectors_list` runs
- **THEN** the adapter answers the permission request with the option `allow`, the provider is called once, and the
  reply holds the call, its response and the text after it, with 49558 input tokens, 125 output tokens and 47342
  input tokens read from the cache

#### Scenario: Pipeline: A recorded tool call that waits for the owner is answered, and so is the prompt after the approval
- **GIVEN** the recording `card`, of a prompt in which the runtime calls `tool_call` for a tool of a connected server,
  and of the next prompt of the same session
- **WHEN** two steps run in that session
- **THEN** the first reply holds the tool call and the text after it, the second the answer alone, the provider is
  called once with the recorded arguments, and each prompt holds the last message alone

## MODIFIED Requirements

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
