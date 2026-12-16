## ADDED Requirements

### Requirement: Core stops when Telegram cannot be asked at start
When the core's `getMe` at start fails for a reason other than a rejected token, the core SHALL write one line
`duq: telegram getMe: <error>` to standard error and exit with code 1.

#### Scenario: Core stops when Telegram cannot be asked at start
- **GIVEN** `DUQ_TELEGRAM_API_URL` pointing to a port nothing listens on
- **WHEN** the core checks the token at start
- **THEN** the check fails with an error that starts with `telegram getMe: `, which the core writes as
  `duq: <error>` before it exits with code 1

### Requirement: A failed turn stays in the context as it was answered
The context of every later model call SHALL hold, after the owner's message of a failed turn, the text the owner
was sent for it, `Turn failed: <error>`, as a message of the assistant, so that the model sees that the turn failed and what the owner was told. The model call after a failed turn SHALL NOT continue the engine session
of the calls before it: it starts a session from the context.

#### Scenario: Message after a failed turn is answered
- **GIVEN** a turn of the owner's message `write a long story` that failed with the engine's time limit
- **WHEN** the owner sends `Reply with the one word: ok`
- **THEN** the owner is sent `ok`

#### Scenario: Session of a failed turn is not continued
- **GIVEN** an engine with sessions, and a turn of the owner's message that failed with the engine's time limit
- **WHEN** the owner sends the next message
- **THEN** the `model.replied` of that turn names another session than the `model.replied` before the failed turn

### Requirement: No error holds the bot token
The text of an error of a call to Telegram, in the log, on standard error and in the journal, SHALL hold `<token>`
in place of the bot's token.

#### Scenario: Error of an unreachable Telegram does not hold the token
- **GIVEN** a configuration whose `DUQ_TELEGRAM_API_URL` names an address nothing listens on
- **WHEN** the core starts
- **THEN** it exits with code 1, and its standard error names the address with `<token>` and does not hold the token

## MODIFIED Requirements

### Requirement: Only the owner's private text is served
The core SHALL ignore an update that is not a message of the owner in the owner's private chat: it stores nothing
and sends nothing. For a message of the owner in the private chat that has no text, the core SHALL send
`Only text messages are supported.` to that chat and run no turn. When that reply cannot be sent, the core SHALL NOT
confirm the update and SHALL exit with the error, so that Telegram delivers the update again after the restart.

#### Scenario: Message of a stranger is ignored
- **WHEN** a user who is not the owner sends the text `hello` to the bot in a private chat, and then the owner sends
  `second`
- **THEN** the stranger receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the group receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the owner receives `Only text messages are supported.` and the journal holds no turn of it

#### Scenario: Unsent fixed reply leaves the update unconfirmed
- **GIVEN** a Telegram channel whose sends fail
- **WHEN** it takes a message of the owner without text in the private chat
- **THEN** taking the update fails with the error of the send, so that its offset is not confirmed

### Requirement: Turns of a chat run one at a time, in order
At most one turn SHALL be running at any moment. Inputs SHALL be given to the engine in the order the journal holds
them, and their answers SHALL be sent in the same order. An answer that could not be sent SHALL end the core with
`duq: <error>` and exit code 1, and the journal SHALL hold no `answer.delivered` of its turn; after the start that
follows, the core SHALL send that answer, from the journal, before the next turn starts.

#### Scenario: Second message waits for the first
- **GIVEN** a running core
- **WHEN** the owner sends a message whose answer takes the model a while, and then `second` before that answer
  arrives
- **THEN** the `turn.started` of `second` follows the `turn.finished` of the first message in the journal
- **AND** the owner receives the answer to the first message and then the answer to `second`, in that order

#### Scenario: Undelivered answer stops the core
- **GIVEN** a journal with a finished turn of the owner's `one` without `answer.delivered`, and a channel whose sends
  fail
- **WHEN** the core delivers the answers of the journal
- **THEN** it stops with the error of the send, and the journal still holds no `answer.delivered` of that turn

#### Scenario: Unsent answer is sent before the next turn
- **GIVEN** a running core whose `sendMessage` of the answer to the owner's `one` has failed
- **WHEN** the core's container has restarted and the owner sends `two`
- **THEN** the log of the stopped core ends with `duq: deliver the answer of telegram:<update id>: <error>`
- **AND** the owner receives the answer to `one` and then the answer to `two`, in that order, and the journal holds
  one `answer.delivered` of each
