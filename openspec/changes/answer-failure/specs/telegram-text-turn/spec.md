## MODIFIED Requirements

### Requirement: An answer that cannot be sent is told to the model
A failed send of a message of a turn's outcome, refused for good (`channel.ErrRefused`) or not, SHALL at once be
appended as `send.failed` with the error's text, closing the turn, and logged as the error `answer not delivered`.
The next model call SHALL carry, after that turn's messages and in the latest `model.replied`'s session, a user
message of how many messages arrived, the kind of the failure and the error, quoted. A send the core's stop cut
short appends and logs nothing.

#### Scenario: Pipeline: An answer that cannot be sent closes its turn and the next turn runs
- **GIVEN** an agent whose channel refuses the send of the answer to the owner's `one` for good with the error
  `the platform refused the message: no such chat`, and sends after it succeed
- **WHEN** the owner sends `one` and then `two`
- **THEN** `Run` has not returned, the journal holds `send.failed` with
  `{"error":"the platform refused the message: no such chat","refused":true}` as the last event of the turn of
  `one`, and no `answer.delivered` and no `answer.undelivered` of it, the log holds one error `answer not
  delivered`, the engine's call for `two` holds, after the assistant's answer to `one`, the user message `[send
  failed: 0 of the messages of the answer above, or of the text sent instead of one, reached the owner; the
  platform refused the next for good: "the platform refused the message: no such chat"]`, and the owner is sent the
  answer to `two`

#### Scenario: Pipeline: An answer that did not arrive closes its turn and is told at the next call
- **GIVEN** an agent whose channel fails the send of the answer to the owner's `one` with the error `E`, which is
  not `channel.ErrRefused`, and sends after it succeed, and whose first `model.replied` names the session `s1`
- **WHEN** the owner sends `one` and then `two`
- **THEN** after `one` the engine was called once and the journal of its turn ends with `send.failed` whose data
  is `{"error":"E"}`; for `two` the engine is called with the session `s1` and messages that hold, after the
  assistant's answer to `one`, the user message `[send failed: 0 of the messages of the answer above, or of the
  text sent instead of one, reached the owner; the next did not arrive and may or may not have been posted: "E"]`
  and then `two`; and the channel was sent the answer to `one` once and then the answer to `two`

#### Scenario: Pipeline: The model is told of the answer that was not delivered
- **GIVEN** a journal whose turn of `one` ends with `answer.undelivered` holding the error `E`, and whose latest
  `model.replied` names the session `s1`
- **WHEN** the owner sends `two`
- **THEN** the engine is called with the session `s1` and messages that hold, after the assistant's answer to `one`,
  the user message `[send failed: 0 of the messages of the answer above, or of the text sent instead of one, reached
  the owner; the platform refused the next for good: "E"]` and then `two`

#### Scenario: Pipeline: A send cut short by the stop leaves the turn to the next start
- **GIVEN** an agent whose channel holds the send of an answer
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, the journal holds none of `answer.delivered`, `answer.undelivered` and
  `send.failed` of that turn, and the log holds no `answer not delivered`

### Requirement: A long answer is continued from the message that was not sent
The core SHALL send an answer one message at a time and append `answer.part`, with the data `{}`, after each
message that has a later one; `answer.delivered` follows the last. After a start the core SHALL send an unfinished
answer whose turn is open beginning with the message after the last `answer.part`, never with the first. Only the
message that was on its way when the core stopped may arrive twice.

#### Scenario: Pipeline: An answer of three messages is recorded message by message
- **GIVEN** an agent whose channel shows the model's answer as three messages
- **WHEN** the owner sends `one` and the answer is delivered
- **THEN** the channel is sent the messages `0`, `1` and `2` of the answer once each, and the turn's journal ends
  with `answer.part`, `answer.part`, `answer.delivered`

#### Scenario: Pipeline: A start continues an answer from the message after the last recorded one
- **GIVEN** a journal with a finished turn whose answer the channel shows as three messages, followed by one
  `answer.part` and no `answer.delivered`
- **WHEN** the agent starts and runs
- **THEN** the channel is sent the messages `1` and `2` of the answer and not the message `0`, and the journal gains
  `answer.part` and `answer.delivered`

#### Scenario: Pipeline: A failed message of a long answer tells the model how many arrived
- **GIVEN** an agent whose channel shows the answer as three messages and fails the send of the message `1` with
  the error `E`, which is not `channel.ErrRefused`
- **WHEN** the owner sends `one` and then `two`
- **THEN** the turn of `one` ends with `answer.part`, `send.failed`, the channel was sent the messages `0` and `1`
  of its answer once each and never the message `2`, and the engine's call for `two` holds `[send failed: 1 of the
  messages of the answer above, or of the text sent instead of one, reached the owner; the next did not arrive and
  may or may not have been posted: "E"]`

#### Scenario: A long answer leaves one answer.part before its answer.delivered
- **GIVEN** the production installation
- **WHEN** the owner asks for forty lines of 1000 letters `a` each, and the answer arrives as two messages
- **THEN** the turn's rows of the table `events` end with one `answer.part` whose `data` is `{}` and then
  `answer.delivered`

## REMOVED Requirements

### Requirement: An answer that did not arrive is sent again before the next turn
**Reason**: The owner decided that nothing is sent again: a failed send is a fact the model reads, not a send the
core repeats.
**Migration**: `An answer that cannot be sent is told to the model` and `A failed send is never sent again`.

## ADDED Requirements

### Requirement: A failed send is stored as send.failed
`send.failed` SHALL be an event of the turn, declared in `internal/agent/events.go`, whose `data` is
`{"error":"<text>"}` for a message that did not arrive and `{"error":"<text>","refused":true}` for one refused for
good. The core SHALL append `answer.undelivered` no more and SHALL read one a journal holds as a `send.failed` of a
message refused for good with its error. No table and no column is added.

#### Scenario: Pipeline: A journal that holds answer.undelivered and send.failed is read at the start
- **GIVEN** a journal with a turn that ends with `answer.undelivered` and a later turn that ends with `send.failed`
- **WHEN** the agent starts and runs
- **THEN** the start succeeds, the engine is not called, and the channel is sent nothing

#### Scenario: An answer that arrives at once leaves no send.failed
- **GIVEN** the production installation
- **WHEN** the owner sends `hello` and the answer arrives
- **THEN** the turn's rows of the table `events` are five, none of them `send.failed`, and the core's log holds no
  `answer not delivered` of that turn

### Requirement: A failed send is never sent again
After a `send.failed` the core SHALL send neither the message that failed nor the messages after it: not when an
input arrives, not after a start. It SHALL make no model call for the failure. A finished turn without
`send.failed`, whose send was never tried or was cut short by the core's stop, SHALL be sent after the start as
before: that is its first send.

#### Scenario: Pipeline: No model call and no send follow a failed send
- **GIVEN** an agent whose channel fails every send with an error that is not `channel.ErrRefused`
- **WHEN** the owner sends `one`
- **THEN** the engine was called once, the channel was sent the answer once, the journal of the turn ends with
  `send.failed`, and `Run` has not returned

#### Scenario: Pipeline: A Turn failed text that cannot be sent closes its turn
- **GIVEN** an agent whose engine fails the step of `one` with `X`, and whose channel fails the send with `E`
- **WHEN** the owner sends `one`
- **THEN** the channel was sent `Turn failed: X` once, the engine was called once, and the journal of the turn
  ends with `turn.finished` holding `{"error":"X"}` and `send.failed` holding `{"error":"E"}`
