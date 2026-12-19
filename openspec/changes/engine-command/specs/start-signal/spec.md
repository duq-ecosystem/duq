## MODIFIED Requirements

### Requirement: Every command of the owner reaches the model marked as a command
A message of the owner that begins with a command of the messenger, as its platform marks it (for Telegram, a
`bot_command` entity at offset 0), SHALL reach the model as any other input, a bare `/start` included. Its
`input.received` SHALL hold the text as sent and the field `command`: the command's name without the slash and without
`@<bot username>`. The core SHALL NOT behave differently by a command's name, except for `engine`, the command of the
core, which it answers by itself.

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
