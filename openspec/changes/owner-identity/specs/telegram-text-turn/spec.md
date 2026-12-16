## REMOVED Requirements

### Requirement: Core reads its Telegram and engine configuration
**Reason**: The core no longer reads `DUQ_TELEGRAM_OWNER_ID`, so the scenario `Owner identifier is not a number` goes.
**Migration**: Replaced by `Core reads three Telegram variables and its engine configuration`, which keeps every other
scenario unchanged.

### Requirement: Only the owner's private text is served
**Reason**: The Telegram channel no longer knows the owner, and a stranger is no longer ignored, so the scenario
`Message of a stranger is ignored` goes.
**Migration**: Replaced by `A private text is served when it is the owner's`, which keeps every other scenario.

## ADDED Requirements

### Requirement: Core reads three Telegram variables and its engine configuration
The core SHALL read the three `DUQ_TELEGRAM_*` variables and `DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`,
`DUQ_ENGINE_DIR` at start. If one is absent, empty, or invalid, `DUQ_ENGINE` names no adapter, an engine path is not
absolute, `DUQ_ENGINE_DIR` cannot be created, or Telegram rejects the token, the core SHALL write one line
`duq: <error>` to standard error and exit with code 1; the error names the variable.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_BOT_TOKEN`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains
  `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Telegram rejects the token
- **GIVEN** `DUQ_TELEGRAM_BOT_TOKEN` holding a token of the bot's format that Telegram rejects
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE_DIR=work`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

### Requirement: A private text is served when it is the owner's
The core SHALL ignore an update that is not a message in a private chat. It SHALL resolve the sender of a private
text through the identity of Duq: the owner's text SHALL be served; anybody else's SHALL get
`This is a private assistant. It does not talk to strangers.` and SHALL NOT be stored. A private message without text
SHALL get `Only text messages are supported.`. An unsent reply SHALL leave the update unconfirmed and stop the core.

#### Scenario: Message of a stranger gets the stranger's reply
- **WHEN** a user who is not the owner sends the text `hello` to the bot in a private chat, and then the owner sends
  `second`
- **THEN** the stranger receives `This is a private assistant. It does not talk to strangers.` and nothing else
- **AND** the owner receives exactly one answer, to `second`, and the journal holds no `input.received` of `hello`

#### Scenario: Pipeline: Message of a stranger is not kept
- **GIVEN** a core whose owner is known in `telegram` as `4242`, and a Telegram channel whose sends fail
- **WHEN** the channel hands over the text `hello` of the sender `41`
- **THEN** handing it over fails with the error of sending the stranger's reply, and neither the inbox nor the journal
  holds anything

#### Scenario: Owner message in a group is ignored
- **WHEN** the owner sends the text `hello` in a group chat, and then sends `second` in the private chat
- **THEN** the group receives nothing, and the owner receives exactly one answer, to `second`

#### Scenario: Owner photo gets the fixed reply
- **WHEN** the owner sends a photo without text in the private chat
- **THEN** the owner receives `Only text messages are supported.` and the journal holds no turn of it

#### Scenario: Unsent fixed reply leaves the update unconfirmed
- **GIVEN** a Telegram channel whose sends fail
- **WHEN** it takes a message without text in a private chat
- **THEN** taking the update fails with the error of the send, so that its offset is not confirmed
