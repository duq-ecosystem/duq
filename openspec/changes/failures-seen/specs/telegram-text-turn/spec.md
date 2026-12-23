## MODIFIED Requirements

### Requirement: An answer that cannot be sent is told to the model
A failed send of a turn's outcome SHALL be appended as `send.failed` closing the turn, and logged as `answer not
delivered`. The next model call SHALL carry how many messages arrived, the failure kind and quoted error in the latest
`model.replied` session. If no turn is open after it, a failure turn SHALL start. A send cut short by stop appends and
logs nothing.

#### Scenario: Pipeline: An answer that cannot be sent closes its turn and the next turn runs
- **GIVEN** an agent whose channel refuses the send of the answer to the owner's `one` for good with the error
  `the platform refused the message: no such chat`, and sends after it succeed
- **WHEN** the owner sends `one` and then `two` are already in the journal when the send of `one` fails
- **THEN** `Run` has not returned, the journal holds `send.failed` with
  `{"error":"the platform refused the message: no such chat","refused":true}` as the last event of the turn of
  `one`, and no `answer.delivered` and no `answer.undelivered` of it, the log holds one error `answer not
  delivered`, the engine's call for `two` holds, after the assistant's answer to `one`, the user message `[send
  failed: 0 of the messages of the answer above, or of the text sent instead of one, reached the owner; the
  platform refused the next for good: "the platform refused the message: no such chat"]`, there is no turn of the
  origin `failure:`, and the owner is sent the answer to `two`

#### Scenario: Pipeline: An answer that did not arrive closes its turn and is told at the next call
- **GIVEN** an agent whose channel fails the send of the answer to the owner's `one` once with the error `E`, which is
  not `channel.ErrRefused`, and sends after it succeed, and whose first `model.replied` names the session `s1`
- **WHEN** the owner sends `one` and no other input is in the journal
- **THEN** the engine is called a second time without an input of the owner, with the session `s1` and messages that
  hold, after the assistant's answer to `one`, the user message `[send failed: 0 of the messages of the answer above,
  or of the text sent instead of one, reached the owner; the next did not arrive and may or may not have been posted:
  "E"]` and the failure wake-up notice; and what the engine answers is sent to the owner

#### Scenario: Pipeline: The model is told of the answer that was not delivered
- **GIVEN** a journal whose turn of `one` ends with `answer.undelivered` holding the error `E`, and whose latest
  `model.replied` names the session `s1`
- **WHEN** the agent starts and runs, and the owner sends `two`
- **THEN** the first start calls the engine for the untold `answer.undelivered` with the session `s1` and messages that
  hold, after the assistant's answer to `one`, the user message `[send failed: 0 of the messages of the answer above,
  or of the text sent instead of one, reached the owner; the platform refused the next for good: "E"]`

#### Scenario: Pipeline: A send cut short by the stop leaves the turn to the next start
- **GIVEN** an agent whose channel holds the send of an answer
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, the journal holds none of `answer.delivered`, `answer.undelivered` and
  `send.failed` of that turn, and the log holds no `answer not delivered`

### Requirement: A reply of the core that cannot be sent is logged
A failed core reply (`reply not sent`) SHALL be logged. A stranger's failed reply starts no turn and stores nothing. A
failed owner `Only text messages are supported.` reply SHALL append `input.received` (`notice`, origin
`failure:<channel>:<id>`). A failed command reply while the core runs SHALL append `fault.noted` (`the reply of the
command /<name> to your owner`); one cut short by stop SHALL NOT be logged or noted.

#### Scenario: Pipeline: A stranger's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent whose owner is known in its channel as `4242`, and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, the journal holds
  nothing, the engine is not called, and `Run` has not returned

#### Scenario: Pipeline: A fixed reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent and a channel whose first send fails with the error `E` and sends after it succeed
- **WHEN** the channel hands over the owner's message without text
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, the journal holds an
  `input.received` of the kind `notice` with origin `failure:<channel>:<message id>`, and the engine is called once
  with `The reply "Only text messages are supported." to a message of your owner without text was not sent: "E"`

#### Scenario: Pipeline: A command's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent with a command `engine` that replies, and a channel whose first send fails with the error `E`
- **WHEN** the channel hands over the owner's `/engine`
- **THEN** the command ran once, handing the message over returns nil, the log holds one error `reply not sent` with `E`,
  the journal holds `fault.noted` with action `the reply of the command /engine to your owner`, and the model is called
  with `[failed: the reply of the command /engine to your owner: "E"]`

#### Scenario: A restart in the middle of a command logs no error
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect` with the address of a server that answers nothing, and
  `docker compose restart duq` is run before the reply
- **THEN** the log of the core that stopped holds no line of the level `ERROR` from the command on, and the owner
  receives the reply to `/connect` once, from the core that started

#### Scenario: Pipeline: A command's reply the stop cut short is not logged
- **GIVEN** the agent running with the recording command `probe`, on a channel whose every send waits for the end of
  its context and returns its error
- **WHEN** the channel hands over the owner's `/probe`, and the context of the run ends
- **THEN** `Run` returns nil, the log holds no line of the level `ERROR`, and the journal holds of the command its
  `input.received` alone

#### Scenario: Pipeline: A command's reply that fails in an ended context of its own is logged while the core runs
- **GIVEN** the agent running with the command `probe`, which replies in a context of its own that has ended, on a
  channel whose every send waits for the end of its context and returns its error
- **WHEN** the channel hands over the owner's `/probe`
- **THEN** the log holds one error `reply not sent` with `context canceled`, and the journal holds the
  `answer.withheld` of the command

#### Scenario: Pipeline: A stranger's reply the stop cut short is logged
- **GIVEN** an agent whose owner is known in its channel as `4242`, on a channel whose every send waits for the end
  of its context and returns its error
- **WHEN** the channel hands over the text `hello` of the sender `41`, and the context of the run ends
- **THEN** handing it over returns nil, and the log holds one error `reply not sent` with `context canceled`

## ADDED Requirements

### Requirement: A failure nobody waits for starts a turn
When no turn is open in the runner and the journal holds a failure (`send.failed`, `answer.undelivered`, `approval.decided`
with `unshown`, or `fault.noted`) after which no model call was started, the runner SHALL append one `input.received` of
the kind `notice` with origin `failure:<seq>`, where `<seq>` is the seq of the latest turn with an untold failure, and
run it. If a turn with an unshown card and a failed answer both occurred in one turn, one failure turn SHALL cover
both.

#### Scenario: Pipeline: Multiple failures in one turn start one failure turn
- **GIVEN** an agent whose model requests an approval and returns text, and a channel that fails both `SendApproval`
  and `Send` once
- **WHEN** the owner sends `one`
- **THEN** one failure turn of origin `failure:` starts and carries both `[unshown approval for ...]` and `[send failed: ...]`

#### Scenario: Pipeline: An ordinary message leaves no fault.noted and no failure origin
- **GIVEN** the production installation
- **WHEN** the owner sends an ordinary text message and `/engine`
- **THEN** the journal holds no `fault.noted` and no origin starting with `failure:`, and `/engine` answers

### Requirement: A failure of the answer to a failure waits for the platform
When the failure turn itself fails to deliver (or fails in the engine), no further failure turn SHALL start until the
default channel signals recovery through `channel.Recovery` (or the core restarts on a working platform, or the owner
sends a new message).

#### Scenario: Pipeline: A platform that stays down calls the engine at most twice
- **GIVEN** an agent whose channel fails every send, and a fake clock
- **WHEN** the owner sends `one` and 24 hours pass without a recovery signal
- **THEN** the engine is called twice (for `one` and for its failure) and no more

#### Scenario: Pipeline: A recovery signal after a failed failure turn starts one more turn
- **GIVEN** an agent in the state where the failure turn could not be delivered
- **WHEN** the default channel signals recovery once, and sends now succeed
- **THEN** the engine is called once more and its answer is sent

#### Scenario: Pipeline: Restarting on a working platform after a failed failure turn sends once
- **GIVEN** a journal where the failure turn ended with `send.failed`
- **WHEN** a second agent starts and runs on that journal with a working channel, and then a third starts and runs
- **THEN** the second runs one failure turn and delivers its answer, and the third runs none

#### Scenario: Pipeline: A failure turn whose engine call fails sends Turn failed and stops
- **GIVEN** an agent whose channel fails the send of `one`, and whose engine fails the subsequent failure turn with `X`
- **WHEN** the owner sends `one` and sends now succeed
- **THEN** the owner is sent `Turn failed: X`, and no further failure turn starts

#### Scenario: Pipeline: Answering a failure with silence withholds the answer
- **GIVEN** an agent whose channel fails the send of `one` once, and whose engine answers the failure turn with `NO_REPLY`
- **WHEN** the owner sends `one`
- **THEN** nothing is sent for the failure turn, and its turn ends with `answer.withheld`

#### Scenario: Pipeline: The channel Recovery contract signals once after a failed poll
- **GIVEN** a channel implementing `channel.Recovery`
- **WHEN** one poll fails and the next succeeds, and then two polls succeed in a row
- **THEN** `Recovered()` receives one signal after the recovery and none after the second success

### Requirement: An error of a tool call is its result
When a tool's `Call` returns an error while its context is alive, the application SHALL log `tool call failed` with
`tool` and `error`, and return `tools.Result{Content: err.Error(), IsError: true}` to the model. When the context
ended, the error SHALL be returned as-is.

#### Scenario: Pipeline: A tool call error reaches the model as an error result
- **GIVEN** an agent with a tool whose `Call` returns an error `boom`
- **WHEN** the model calls that tool
- **THEN** the model receives a tool result with `IsError: true` and content `boom`, and finishes the turn

#### Scenario: Pipeline: A tool call cut short by stop returns without finishing the turn
- **GIVEN** an agent with a tool whose `Call` blocks until context cancellation and returns `context.Canceled`
- **WHEN** `Run` stops while the tool is running
- **THEN** `Run` returns nil and the journal holds no `turn.finished` for that turn

### Requirement: Every failure goes where the table of failures says
Failures SHALL route as: tool call -> tool result; answer/card/buttons/command/command-reply/owner-fixed-reply ->
model (`fault`/`failure:`); sign-in end -> `Notify`; model call -> owner `Turn failed:` + next call; engine down ->
owner; stranger reply/draft/spinner/poll-repeat/node-stream/MCP-close -> log (see design); journal/DB/start -> core
exits.

#### Scenario: Pipeline: An untold send.failed in an existing journal wakes the model on start
- **GIVEN** a journal ending with `send.failed`
- **WHEN** the first agent starts and runs, and then a second agent starts and runs
- **THEN** the first agent makes one failure turn, and the second makes none

### Requirement: The core itself never sends a failed send again
After a `send.failed` the core SHALL send neither the message that failed nor the messages after it: not when an
input arrives, not after a start. A finished turn without `send.failed`, whose send was never tried or was cut short by
the core's stop, SHALL be sent after the start as before: that is its first send.

#### Scenario: Pipeline: The core itself sends nothing again after a failed send
- **GIVEN** an agent whose channel fails the send of the answer to `one` once with an error that is not
  `channel.ErrRefused`, and sends after it succeed
- **WHEN** the owner sends `one`
- **THEN** the channel was asked to send the answer to `one` once, the engine was called a second time with the failure
  notice, and its new answer was sent to the owner

#### Scenario: Pipeline: A Turn failed text that cannot be sent closes its turn
- **GIVEN** an agent whose engine fails the step of `one` with `X`, and whose channel fails the send of `Turn failed: X`
  with `E` and succeeds afterwards
- **WHEN** the owner sends `one`
- **THEN** the channel was sent `Turn failed: X` once, the journal of `one` ends with `turn.finished` holding
  `{"error":"X"}` and `send.failed` holding `{"error":"E"}`, and the engine is called again for the failure

## REMOVED Requirements

### Requirement: A failed send is never sent again
**Reason**: Replaced with updated rule where the core itself sends nothing again while the model is called for the failure.
**Migration**: None.
