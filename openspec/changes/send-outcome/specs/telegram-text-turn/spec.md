## ADDED Requirements

### Requirement: An answer that did not arrive is sent again before the next turn
A message of a turn's outcome that did not arrive (the platform did not answer or cannot take it now, or the send
was cut short) SHALL be logged as the warning `answer did not arrive`, append nothing and leave the turn open. The
core SHALL send it again, and the messages after it, when it next advances its turns, at the next input or after
the next start, before any later turn, with no timer, pause, count or limit of such sends. That message may reach
the owner twice.

#### Scenario: Pipeline: An answer that did not arrive is sent again before the next turn
- **GIVEN** an agent whose channel fails the send of the answer to the owner's `one` with an error that is not
  `channel.ErrRefused`, and sends after it succeed
- **WHEN** the owner sends `one` and then `two`
- **THEN** after `one` the journal holds neither `answer.delivered` nor `answer.undelivered` of its turn and the log
  holds one warning `answer did not arrive`; after `two` the channel was sent the answer to `one` twice and then the
  answer to `two`, and the turn of `one` ends with `answer.delivered`

#### Scenario: Pipeline: A message of a long answer that did not arrive is the one sent again
- **GIVEN** an agent whose channel shows the answer to `one` as three messages and fails the send of the message
  `1` with an error that is not `channel.ErrRefused`, once
- **WHEN** the owner sends `one` and then `two`
- **THEN** the channel is sent the messages `0`, `1` and `2` of the answer to `one` once each and then the answer to
  `two`

## MODIFIED Requirements

### Requirement: Only the runner turns an ended context into a stop
A part of `internal/agent` SHALL return the error of a port as it is and SHALL nowhere ask whether its context has
ended. `Run` alone SHALL decide the stop of the core, by what an error is: it returns nil for a part that ended with
the error of the ended context, and returns every other error, also one that comes after the stop. What the stop cut
short SHALL leave nothing in the journal, which appends nothing in an ended context. One method of the turns SHALL
write a failed turn.

#### Scenario: Pipeline: A stop during a model call leaves the turn open
- **GIVEN** an agent whose engine is working on the turn of the owner's `first`
- **WHEN** the context of `Run` ends and the engine's call returns the context's error
- **THEN** `Run` returns nil, and the journal holds the `turn.started` of that turn and no `turn.finished`

#### Scenario: Pipeline: An error that is not the stop is the error of Run after the stop too
- **GIVEN** an agent whose engine is working on a turn, and a journal that refuses every append with the error `E`
  from the moment the context of `Run` ends
- **WHEN** the context of `Run` ends and the engine's call returns the context's error
- **THEN** `Run` returns `E`

#### Scenario: A core stopped during a turn answers after its start
- **GIVEN** the production installation
- **WHEN** the owner sends `Write a story of about 300 words about a duck.` and the core is restarted while the draft
  grows
- **THEN** after the start the owner receives the story once and no `Turn failed`, and the journal holds one
  `turn.finished` of that turn, without an error

### Requirement: An answer that cannot be sent is told to the model
When the platform refuses a message of a turn's outcome for good (`channel.ErrRefused`), the core SHALL log the
error `answer not delivered` and append `answer.undelivered` with the error's text, closing the turn. The next call
SHALL carry, after that turn's messages and in the latest `model.replied`'s session, the user message `[undelivered:
<k> of the messages of the answer above, or of the text sent instead of one, reached the owner before the send
failed: <error>]`.

#### Scenario: Pipeline: An answer that cannot be sent closes its turn and the next turn runs
- **GIVEN** an agent whose channel refuses the send of the answer to the owner's `one` for good with the error
  `the platform refused the message: no such chat`, and sends after it succeed
- **WHEN** the owner sends `one` and then `two`
- **THEN** `Run` has not returned, the journal holds `answer.undelivered` with
  `{"error":"the platform refused the message: no such chat"}` for the turn of `one` and no `answer.delivered` of
  it, the log holds one error `answer not delivered`, and the owner is sent the answer to `two`

#### Scenario: Pipeline: The model is told of the answer that was not delivered
- **GIVEN** a journal whose turn of `one` ends with `answer.undelivered` holding the error `E`, and whose latest
  `model.replied` names the session `s1`
- **WHEN** the owner sends `two`
- **THEN** the engine is called with the session `s1` and messages that hold, after the assistant's answer to `one`,
  the user message `[undelivered: 0 of the messages of the answer above, or of the text sent instead of one, reached
  the owner before the send failed: E]` and then `two`

#### Scenario: Pipeline: A send cut short by the stop leaves the turn to the next start
- **GIVEN** an agent whose channel holds the send of an answer
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, and the journal holds neither `answer.delivered` nor `answer.undelivered` of that turn

### Requirement: A long answer is continued from the message that was not sent
The core SHALL send an answer one message at a time and append `answer.part`, with the data `{}`, after each
message that has a later one; `answer.delivered` follows the last. After a start, and after a message that did not
arrive, the core SHALL send an unfinished answer beginning with the message after the last `answer.part`, never
with the first. Only the message that was on its way when the core stopped, or that did not arrive, may arrive
twice.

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
- **GIVEN** an agent whose channel shows the answer as three messages and refuses the send of the message `1` for
  good with the error `the platform refused the message: E`
- **WHEN** the owner sends `one` and then `two`
- **THEN** the turn of `one` ends with `answer.part`, `answer.undelivered`, and the engine's call for `two` holds
  `[undelivered: 1 of the messages of the answer above, or of the text sent instead of one, reached the owner before
  the send failed: the platform refused the message: E]`

#### Scenario: A long answer leaves one answer.part before its answer.delivered
- **GIVEN** the production installation
- **WHEN** the owner asks for forty lines of 1000 letters `a` each, and the answer arrives as two messages
- **THEN** the turn's rows of the table `events` end with one `answer.part` whose `data` is `{}` and then
  `answer.delivered`
