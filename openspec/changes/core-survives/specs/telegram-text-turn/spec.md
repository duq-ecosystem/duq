## MODIFIED Requirements

### Requirement: Accepted updates are stored before they are confirmed
The core SHALL append each accepted message to the journal and SHALL confirm its update to Telegram, by asking for
the next offset, only after the journal has stored it. The origin SHALL be `telegram:<chat id>/<message id>` for a
message and `telegram:press/<callback query id>` for a press, never the update's identifier, which Telegram may
give again after a week without updates. An update that Telegram delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core
- **WHEN** Telegram delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** the owner receives exactly one answer, and the journal holds one `input.received` with the origin of that
  message

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine is working on a turn of the owner's text `first`, and the owner's later text
  `hello` already in the journal
- **WHEN** the core is stopped and started again
- **THEN** the owner receives the answer to `first` and then the answer to `hello`, each once, and no
  `Turn failed` message

#### Scenario: Pipeline: Two messages that arrive under one update identifier are two inputs
- **GIVEN** a Telegram channel whose polls deliver update `7` with message `41` of chat `5`, and later update `7`
  again with message `42` of chat `5`
- **WHEN** `Receive` takes both
- **THEN** it hands over the identifiers `5/41` and `5/42`

#### Scenario: A message is stored under its chat and its number
- **GIVEN** the production installation
- **WHEN** the owner sends `hello`, and the table `events` is read with `psql`
- **THEN** the `origin` of its `input.received` is `telegram:<chat id>/<message id>`

### Requirement: What telegram-text-turn stores
The capability SHALL store the conversation in the table `events` and nowhere else: one row per event, appended,
never changed or deleted; `turn` names the `seq` of the turn's `input.received`, and `origin`, unique, is
`<channel>:<message id>` of an input. `data` is `json`, not `jsonb`: it keeps the text the core wrote, and `jsonb`
refuses a text that holds the escape `\u0000`. The table exists because the journal is the single source of truth
of the conversation (`A-6`). It keeps no secret.

#### Scenario: Core creates the table of the journal
- **GIVEN** an empty database
- **WHEN** the core has started
- **THEN** the database holds the table `events` as `0001_schema.sql` declares it and `0003_events_json.sql` changes
  it:

```sql
CREATE TABLE events (
    seq        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn       bigint      REFERENCES events (seq),
    type       text        NOT NULL,
    origin     text        UNIQUE,
    data       json        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
```

#### Scenario: The journal of an existing installation keeps its rows as json
- **GIVEN** the production installation, whose table `events` holds rows written while `data` was `jsonb`
- **WHEN** the new version is deployed, and `\d events` and the latest rows are read with `psql`
- **THEN** the column `data` has the type `json`, the count of rows is the count before the deployment, and the
  owner's next message is answered

#### Scenario: Pipeline: An event that holds the escape of the zero character is appended and read back
- **GIVEN** the journal of Postgres
- **WHEN** an event whose `data` is `{"content":"a\u0000b"}` is appended, and the journal is read
- **THEN** the append succeeds, and the event read holds that `data`

## REMOVED Requirements

### Requirement: Turns of a chat run one at a time, in order
**Reason**: it has an answer that cannot be sent end the core with exit code 1, to be sent again after the restart;
the owner decided that no failure of a send stops the core.
**Migration**: the requirement `Turns run one at a time, and no send stops the core` keeps the order of the turns
and the scenario `Second message waits for the first`; `An answer that cannot be sent is told to the model` states
what a failed send does.

### Requirement: A private message is served when it is the owner's
**Reason**: two of its scenarios require a reply that cannot be sent to fail the handover and leave the update
unconfirmed, which stops the core and repeats at every start.
**Migration**: the requirement `Only the owner's private messages are served` keeps the behaviour and the other
four scenarios; `A reply of the core that cannot be sent is logged` states what a failed reply does.

### Requirement: A press acknowledged too late is still taken
**Reason**: its second scenario requires any other failure of the acknowledgement to fail the update, which stops
the core though the press is already in the journal.
**Migration**: the requirement `A press is confirmed whatever its acknowledgement answers` keeps the first scenario.

## ADDED Requirements

### Requirement: Turns run one at a time, and no send stops the core
At most one turn SHALL be running at any moment. Inputs SHALL be given to the engine in the order the journal holds
them, and their answers SHALL be sent in the same order. A finished turn whose answer was not sent when the core
stopped SHALL be sent after the start that follows, from the journal, before the next turn starts. No failure of a
send SHALL stop the core.

#### Scenario: Second message waits for the first
- **GIVEN** a running core
- **WHEN** the owner sends a message whose answer takes the model a while, and then `second` before that answer
  arrives
- **THEN** the `turn.started` of `second` follows the `turn.finished` of the first message in the journal
- **AND** the owner receives the answer to the first message and then the answer to `second`, in that order

#### Scenario: Pipeline: An answer the journal holds unsent is sent at the start
- **GIVEN** a journal with a finished turn of the owner's `one` without `answer.delivered`
- **WHEN** the agent starts and runs, and the owner then sends `two`
- **THEN** the channel is sent the answer to `one` and then the answer to `two`, and the journal holds one
  `answer.delivered` of each

### Requirement: Only the owner's private messages are served
The core SHALL ignore updates other than private messages and private `callback_query` presses. Through `identity`,
the owner's texts and presses SHALL be served; a stranger's message SHALL get
`This is a private assistant. It does not talk to strangers.` unstored, and a stranger's press SHALL be ignored
unstored.

#### Scenario: Pipeline: Message of a stranger gets the stranger's reply
- **GIVEN** a core whose owner is known in the channel in memory `example` as `4242`
- **WHEN** the channel hands over the text `hello` of the sender `41`, and then the text `second` of the owner
- **THEN** the channel is sent `This is a private assistant. It does not talk to strangers.` to `41`, then one answer
  to `4242`, and nothing else
- **AND** the journal holds one new `input.received`, the one of `second`

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the group receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the owner receives `Only text messages are supported.` and the journal holds no turn of it

#### Scenario: Pipeline: Telegram channel sends an approval card, receives the button callback and clears the buttons
- **GIVEN** a Telegram channel talking to a round-tripper transport
- **WHEN** `SendApproval` is called for approval `7-1`, `Receive` takes a private `callback_query` pressing `Approve` on
  `7-1`, and `ResolveApproval` is called for the card's message
- **THEN** `SendApproval` posts a message with inline buttons `Approve` (`ap:7-1:1`) and `Reject` (`ap:7-1:0`),
  `Receive` hands an `Inbound` whose `Press` is the `ApprovalPress` of `7-1`, approved, to `accept` and calls
  `answerCallbackQuery` only after `accept` returns nil, and `ResolveApproval` edits the message removing the inline
  keyboard

### Requirement: A reply of the core that cannot be sent is logged
A reply the core makes by itself, the stranger's, the fixed `Only text messages are supported.` or a command's,
that cannot be sent SHALL be logged as the error `reply not sent` with the cause. Its message counts as handled:
handing it over succeeds, its update is confirmed, nothing of it is stored, and the core keeps working.

#### Scenario: Pipeline: A stranger's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent whose owner is known in its channel as `4242`, and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, the journal holds
  nothing, and `Run` has not returned

#### Scenario: Pipeline: A fixed reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the owner's message without text
- **THEN** handing it over returns nil, the log holds one error `reply not sent` with `E`, and the journal holds
  nothing

#### Scenario: Pipeline: A command's reply that cannot be sent is logged and the message is handled
- **GIVEN** an agent with a command `engine` that replies, and a channel whose sends fail with the error `E`
- **WHEN** the channel hands over the owner's `/engine`
- **THEN** the command ran once, handing the message over returns nil, and the log holds one error `reply not sent`
  with `E`

### Requirement: A press is confirmed whatever its acknowledgement answers
A press that the application accepted SHALL be confirmed to Telegram whatever `answerCallbackQuery` answers: the
press is in the journal, and the acknowledgement only stops the button's spinner. A failed acknowledgement SHALL be
logged as the error `telegram press not acknowledged`.

#### Scenario: Pipeline: A press acknowledged too late is still taken
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `400` and the description
  `Bad Request: query is too old and response timeout expired or query ID is invalid`
- **WHEN** `Receive` takes update `55`, a private `callback_query` pressing `Approve` on `7-1`
- **THEN** the press is handed to `accept` once, `Receive` does not fail, and the next poll asks from offset `56`

#### Scenario: Pipeline: A press whose acknowledgement fails is confirmed and the failure logged
- **GIVEN** a Telegram channel whose `answerCallbackQuery` is refused with `500`
- **WHEN** `Receive` takes update `55`, a private `callback_query` pressing `Approve` on `7-1`
- **THEN** `Receive` does not fail, the log holds one error `telegram press not acknowledged`, and the next poll asks
  from offset `56`

### Requirement: An answer that cannot be sent is told to the model
When the send of a turn's outcome fails while the core runs, the core SHALL log the error `answer not delivered`
and append `answer.undelivered` with the error's text, which closes the turn. The next model call SHALL carry,
after that turn's messages and in a new engine session, the user message
`[undelivered answer: <k> of its messages reached the owner before the send failed: <error>]`. A send cut short
by the core's stop appends nothing.

#### Scenario: Pipeline: An answer that cannot be sent closes its turn and the next turn runs
- **GIVEN** an agent whose channel fails the send of the answer to the owner's `one` with the error `E`, and sends
  after it succeed
- **WHEN** the owner sends `one` and then `two`
- **THEN** `Run` has not returned, the journal holds `answer.undelivered` with `{"error":"E"}` for the turn of `one`
  and no `answer.delivered` of it, the log holds one error `answer not delivered`, and the owner is sent the answer
  to `two`

#### Scenario: Pipeline: The model is told of the answer that was not delivered
- **GIVEN** a journal whose turn of `one` ends with `answer.undelivered` holding the error `E`, and whose latest
  `model.replied` names the session `s1`
- **WHEN** the owner sends `two`
- **THEN** the engine is called with an empty session and messages that hold, after the assistant's answer to `one`,
  the user message `[undelivered answer: 0 of its messages reached the owner before the send failed: E]` and then
  `two`

#### Scenario: Pipeline: A send cut short by the stop leaves the turn to the next start
- **GIVEN** an agent whose channel holds the send of an answer
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, and the journal holds neither `answer.delivered` nor `answer.undelivered` of that turn

### Requirement: A long answer is continued from the message that was not sent
The core SHALL send an answer one message at a time and append `answer.part`, with the data `{}`, after each
message that has a later one; `answer.delivered` follows the last. After a start, the core SHALL send an unfinished
answer beginning with the message after the last `answer.part`, never with the first. Only the message that was on
its way when the core stopped may arrive twice.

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
- **GIVEN** an agent whose channel shows the answer as three messages and fails the send of the message `1` with the
  error `E`
- **WHEN** the owner sends `one` and then `two`
- **THEN** the turn of `one` ends with `answer.part`, `answer.undelivered`, and the engine's call for `two` holds
  `[undelivered answer: 1 of its messages reached the owner before the send failed: E]`

#### Scenario: A long answer leaves one answer.part before its answer.delivered
- **GIVEN** the production installation
- **WHEN** the owner asks for forty lines of 1000 letters `a` each, and the answer arrives as two messages
- **THEN** the turn's rows of the table `events` end with one `answer.part` whose `data` is `{}` and then
  `answer.delivered`
