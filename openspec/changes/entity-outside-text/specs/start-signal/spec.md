## MODIFIED Requirements

### Requirement: Every command of the owner reaches the model marked as a command
A message of the owner with a `bot_command` entity at offset 0 inside its text SHALL reach the model with `command`
(without `/` or `@<bot username>`). If that entity lies outside the text, the adapter SHALL log
`telegram entity outside its text` with `chat` and `message`, and hand the message over as plain text without a
command. The core SHALL answer only `engine`, `connect`, `connectors`, `key` by itself.

#### Scenario: A bare start of the owner reaches the model
- **GIVEN** a running core
- **WHEN** the owner presses Start in the bot's chat, or sends `/start`
- **THEN** the journal holds an `input.received` whose message text is `/start` and whose `command` is `start`,
  followed by the `turn.started` and the `model.replied` of its turn
- **AND** the owner receives the model's answer, or nothing when the model answers `NO_REPLY`

#### Scenario: A start with the bot's username carries the bare name
- **WHEN** the owner sends `/start@<bot username>`
- **THEN** the journal holds an `input.received` whose `command` is `start`

#### Scenario: A command with text carries its name and keeps the text
- **WHEN** the owner sends `/start hello`
- **THEN** the journal holds an `input.received` whose message text is `/start hello` and whose `command` is `start`

#### Scenario: A slash without the platform's mark is no command
- **WHEN** the owner sends a text that begins with `/` and Telegram marks no `bot_command` at offset 0
- **THEN** the journal's `input.received` has no `command`, and the model sees the text as written

#### Scenario: Pipeline: An entity outside the text is handed over as plain text and reception continues
- **GIVEN** a Telegram channel
- **WHEN** `Receive` takes a private message `/a` with a `bot_command` entity at offset 0 of length `9`, `0`, or `-1`,
  followed by another private message `hello`
- **THEN** `/a` is handed to `accept` with its text and no command, `telegram entity outside its text` is logged with
  `chat` and `message`, and `hello` is taken in the next update

#### Scenario: Pipeline: An error of accept stops Receive without confirming the update
- **GIVEN** a Telegram channel whose `accept` returns an error
- **WHEN** `Receive` takes a private message
- **THEN** `Receive` returns that error and does not advance the offset past the update
