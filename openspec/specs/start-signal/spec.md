# start-signal Specification

## Purpose

A messenger's client sends its own signals to Duq as commands. Each channel declares the commands it knows and what
each means to Duq; the start signal of the client gets no answer, and every other command reaches the model.

## Requirements

### Requirement: A bare start command of the owner gets nothing
When the owner sends, in the private chat, a message that is the command `start` alone, as Telegram marks it (a
`bot_command` entity at offset 0 that spans the whole text: `/start` or `/start@<bot username>`), the core SHALL
confirm the update to Telegram and SHALL do nothing else: no model call, no draft, no message, and no row in the
journal.

#### Scenario: A bare start of the owner is not answered
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner presses Start in the bot's chat, or sends `/start`, and then sends `hello`
- **THEN** the owner sees no draft and receives no message for `/start`, and then receives the answer to `hello`
- **AND** the table `events` holds no row whose message text is `/start`, and the first new row is the
  `input.received` of `hello`

#### Scenario: A bare start with the bot's username is not answered
- **GIVEN** a running core
- **WHEN** the owner sends `/start@<bot username>`
- **THEN** the owner sees no draft and receives no message, and the table `events` holds no new row

### Requirement: A command the channel does not declare reaches the model
A message whose command is not declared by its channel, a message that is a declared command followed by other text,
and a message that starts with `/` without Telegram's `bot_command` entity at offset 0 SHALL reach the model as an
ordinary message, as any other text of the owner does.

#### Scenario: An undeclared command reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/help`
- **THEN** the journal holds an `input.received` whose message text is `/help`, followed by the `turn.started` and the
  `model.replied` of its turn

#### Scenario: A start command with text reaches the model
- **GIVEN** a running core
- **WHEN** the owner sends `/start hello`
- **THEN** the journal holds an `input.received` whose message text is `/start hello`, followed by the `turn.started`
  of its turn

### Requirement: A stranger's start command gets the stranger's reply
The owner check SHALL come before the command: anybody but the owner who sends `/start` SHALL receive
`This is a private assistant. It does not talk to strangers.`, and nothing of the message SHALL be kept, as for any
other text of a stranger.

#### Scenario: A stranger's start gets the stranger's reply
- **WHEN** a user who is not the owner presses Start in the bot's chat
- **THEN** the user receives `This is a private assistant. It does not talk to strangers.` and nothing else, and the
  table `events` holds no new row

### Requirement: Pairing by the start link is unchanged
During the pairing, a private message `/start <code>` SHALL still make its sender the owner, as `owner-identity`
states.

#### Scenario: The owner is still paired by the start link
- **GIVEN** an installation waiting for the owner in Telegram
- **WHEN** the owner opens the pairing link and presses Start
- **THEN** the installer prints the owner, and Duq greets the owner in Telegram
