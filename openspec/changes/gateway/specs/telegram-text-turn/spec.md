## MODIFIED Requirements

### Requirement: Core migrates its database at start
Before it starts listening, the gateway SHALL bring the database schema to the version its build carries by applying
the migrations it embeds, in order, each exactly once. If the database cannot be reached or a migration fails, the
gateway SHALL write one line `duq-gateway: <error>` to standard error and exit with code 1. The core SHALL apply no
migration; if the database cannot be reached at its start it SHALL write one line `duq: <error>` and exit with code 1.

#### Scenario: Core migrates an empty database
- **GIVEN** an empty database
- **WHEN** the gateway is started and has written the `listening` line
- **THEN** the tables `events` and `secrets` exist and the tables `turns` and `sessions` do not
- **AND** a second start of the gateway against the same database also writes the `listening` line

#### Scenario: Core stops when the database is unreachable at start
- **GIVEN** `DUQ_POSTGRES_DSN` pointing to a closed port
- **WHEN** the core is started, and the gateway is started
- **THEN** each exits with code 1 and its standard error is one line that starts with the program's name and `: ` and
  contains `DUQ_POSTGRES_DSN`

### Requirement: Core reads three Telegram variables and its engine configuration
The gateway SHALL read the `DUQ_TELEGRAM_*` variables of `.env.example` at start, and the core SHALL read
`DUQ_ENGINE`, `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR`. If one is absent, empty, or invalid, `DUQ_ENGINE` names no
adapter, an engine path is not absolute, `DUQ_ENGINE_DIR` cannot be created, or Telegram rejects the kept token, the
program SHALL write one line `<program>: <error>` to standard error and exit with code 1; the error names the
variable, or the channel's credential.

#### Scenario: Telegram variable absent
- **GIVEN** an environment without `DUQ_TELEGRAM_API_URL`
- **WHEN** the gateway is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-gateway: ` and contains
  `DUQ_TELEGRAM_API_URL`

#### Scenario: Telegram rejects the token
- **GIVEN** a store of secrets holding, for the channel `telegram`, a token of the bot's format that Telegram rejects
- **WHEN** the gateway is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-gateway: ` and names the
  credential of the channel `telegram`

#### Scenario: Unknown engine name
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq: ` and contains `DUQ_ENGINE`

#### Scenario: Engine directory is relative
- **GIVEN** `DUQ_ENGINE_DIR=work`
- **WHEN** the core is started
- **THEN** it exits with code 1 and standard error contains `DUQ_ENGINE_DIR`

### Requirement: Core stops when Telegram cannot be asked at start
When the gateway's `getMe` at start fails for a reason other than a rejected token, the gateway SHALL write one line
`duq-gateway: telegram getMe: <error>` to standard error and exit with code 1.

#### Scenario: Core stops when Telegram cannot be asked at start
- **GIVEN** `DUQ_TELEGRAM_API_URL` pointing to a port nothing listens on
- **WHEN** the gateway checks the token at start
- **THEN** the check fails with an error that starts with `telegram getMe: `, which the gateway writes as
  `duq-gateway: <error>` before it exits with code 1

### Requirement: A private text is served when it is the owner's
The gateway SHALL ignore an update that is not a message in a private chat. It SHALL resolve the sender of a private
text through the identity of Duq: the owner's text SHALL be served; anybody else's SHALL get
`This is a private assistant. It does not talk to strangers.` and SHALL NOT be stored. A private message without text
SHALL get `Only text messages are supported.`. An unsent reply SHALL leave the update unconfirmed and stop the gateway.

#### Scenario: Message of a stranger gets the stranger's reply
- **WHEN** a user who is not the owner sends the text `hello` to the bot in a private chat, and then the owner sends
  `second`
- **THEN** the stranger receives `This is a private assistant. It does not talk to strangers.` and nothing else
- **AND** the owner receives exactly one answer, to `second`, and the journal holds no `input.received` of `hello`

#### Scenario: Pipeline: Message of a stranger is not kept
- **GIVEN** a gateway whose owner is known in `telegram` as `4242`, and a Telegram channel whose sends fail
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

### Requirement: No error holds the bot token
The text of an error of a call to Telegram, in the log, on standard error and in the journal, SHALL hold `<token>`
in place of the bot's token.

#### Scenario: Error of an unreachable Telegram does not hold the token
- **GIVEN** a configuration whose `DUQ_TELEGRAM_API_URL` names an address nothing listens on
- **WHEN** the gateway starts
- **THEN** it exits with code 1, and its standard error names the address with `<token>` and does not hold the token

### Requirement: Accepted updates are stored before they are confirmed
The gateway SHALL put each accepted message into the inbox, with the origin `telegram:<update id>`, and SHALL confirm
the update to Telegram, by asking for the next offset, only after the bus has stored it. An update that Telegram
delivers again SHALL NOT create a second turn.

#### Scenario: Redelivered update is answered once
- **GIVEN** a running core
- **WHEN** Telegram delivers the same update, a text `hello` of the owner, in two `getUpdates` answers
- **THEN** the owner receives exactly one answer, and the journal holds one `input.received` with the origin of that
  update

#### Scenario: Update received before a stop is answered after the start
- **GIVEN** a running core whose engine is working on a turn of the owner, and the owner's later text `hello` already
  in the journal
- **WHEN** the core is stopped and started again
- **THEN** the owner receives `Turn failed: the core restarted.` and then the answer to `hello`

