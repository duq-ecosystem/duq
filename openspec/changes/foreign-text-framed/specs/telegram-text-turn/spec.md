## MODIFIED Requirements

### Requirement: A failed turn stays in the context as it was answered
The context of every later model call SHALL hold, after the owner's message of a failed turn, the core's note as a
user message: `[the turn of the message above failed before it produced an answer: "<error>". The core sends the
owner "Turn failed: <error>" instead of an answer; no answer is owed for that message]`, both in Go's quoted form,
and no `Turn failed: <error>` as a message of the assistant. The call after a failed turn SHALL start an engine
session from the context.

#### Scenario: Message after a failed turn is answered
- **GIVEN** a turn of the owner's message `write a long story` that failed with the engine's time limit
- **WHEN** the owner sends `Reply with the one word: ok`
- **THEN** the owner is sent `ok`

#### Scenario: Session of a failed turn is not continued
- **GIVEN** an engine with sessions, and a turn of the owner's message that failed with the engine's time limit
- **WHEN** the owner sends the next message
- **THEN** the `model.replied` of that turn names another session than the `model.replied` before the failed turn

#### Scenario: Duq does not take a failed turn for an answer that was not delivered
- **GIVEN** the production installation, whose owner received `Turn failed: ` for a message
- **WHEN** the owner then asks Duq `What happened to my last message?`
- **THEN** the answer says that the turn failed and why, and that the owner was shown `Turn failed: …` in place of an
  answer; it does not say that an answer was written and then lost in delivery: that it failed to send, could not be
  sent, or was sent and did not reach the owner

#### Scenario: Pipeline: The context holds a failed turn as the core's note
- **GIVEN** an engine that answers `first`, fails `second` with `the model did not answer in time`, and answers `third`
- **WHEN** the owner sends the three messages
- **THEN** the third model call is given, in a new session, `first`, its answer, `second`, the user message `[the turn
  of the message above failed before it produced an answer: "the model did not answer in time". The core sends the
  owner "Turn failed: the model did not answer in time" instead of an answer; no answer is owed for that message]`,
  and `third`

### Requirement: An answer that cannot be sent is told to the model
When the platform refuses a message of a turn's outcome for good (`channel.ErrRefused`), the core SHALL log the
error `answer not delivered` and append `answer.undelivered` with the error's text, closing the turn. The next call
SHALL carry, after that turn's messages and in the latest `model.replied`'s session, the user message `[undelivered:
<k> of the messages of the answer above, or of the text sent instead of one, reached the owner before the send
failed: "<error>"]`, the error quoted.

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
  the owner before the send failed: "E"]` and then `two`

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
  the send failed: "the platform refused the message: E"]`

#### Scenario: A long answer leaves one answer.part before its answer.delivered
- **GIVEN** the production installation
- **WHEN** the owner asks for forty lines of 1000 letters `a` each, and the answer arrives as two messages
- **THEN** the turn's rows of the table `events` end with one `answer.part` whose `data` is `{}` and then
  `answer.delivered`

### Requirement: The package internal/agent imports ports only
`internal/agent` SHALL import the standard library, `internal/dialog`, `internal/approval`, `internal/said` and the
port packages `internal/engine`, `internal/channel`, `internal/command`, `internal/identity`, `internal/journal` and
`internal/tools`, and of the libraries `golang.org/x/sync/errgroup`, and nothing else: no adapter, no `internal/engine/adapter`, no `internal/channel/adapter`, and none
of `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`. Only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The import rules of the application hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/agent` that imports any other package of this module, or one
  of the six refused packages of the standard library, fails it
