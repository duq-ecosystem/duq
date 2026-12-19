# start-signal Specification

## Purpose

A messenger's client sends its own signals to Duq as commands. Every command of the owner, a bare `/start` included,
reaches the model marked as a command, and the model chooses whether to answer it.

## Requirements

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

### Requirement: The model sees the command's mark
The model SHALL see the message of an input with a command preceded by the line `[command /<name>]`, and a message
without one as written; a text that begins with `/` without the platform's mark carries no command.

#### Scenario: The model sees the mark
- **WHEN** the core makes the model call of the turn of the owner's `/help`
- **THEN** the message of that input in the call is `[command /help]`, a line break, and `/help`
