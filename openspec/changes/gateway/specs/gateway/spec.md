## Purpose

The gateway is the one place where Duq meets the outside world and the one place that holds its keys. It is a process
of its own: it runs the channel, checks who writes, and keeps every secret sealed in the database. The core holds no
key of a channel.

## ADDED Requirements

### Requirement: The gateway is a process of its own
The stack SHALL run the program `duq-gateway` as the service `gateway`, from the image of the core. At start it SHALL
read `DUQ_GATEWAY_HTTP_ADDR`, `DUQ_POSTGRES_DSN`, `DUQ_NATS_URL`, `DUQ_DEFAULT_CHANNEL` and `DUQ_GATEWAY_STORE_KEY`
(64 hexadecimal digits); if one is absent or invalid, it SHALL write `duq-gateway: <error>` naming the variable and
exit with code 1. An unknown argument SHALL be rejected with `duq-gateway: unexpected argument: <argument>`.

#### Scenario: Pipeline: Gateway variable absent
- **GIVEN** an environment without `DUQ_GATEWAY_STORE_KEY`
- **WHEN** the gateway is started
- **THEN** it exits with code 1 and standard error is one line that starts with `duq-gateway: ` and contains
  `DUQ_GATEWAY_STORE_KEY`

#### Scenario: Pipeline: Store key of a wrong form
- **GIVEN** `DUQ_GATEWAY_STORE_KEY=abc`
- **WHEN** the gateway is started
- **THEN** it exits with code 1 and standard error contains `DUQ_GATEWAY_STORE_KEY`

#### Scenario: Pipeline: Extra argument of the gateway
- **WHEN** `duq-gateway extra` is run
- **THEN** the exit code is 1 and standard error is `duq-gateway: unexpected argument: extra`

### Requirement: The gateway reports health
`GET /health` of the gateway SHALL return the JSON object the core's `/health` returns, with the fields `version`,
`postgres` and `nats` and the same statuses. The gateway SHALL listen only after it has applied the migrations and
the platform has accepted the channel's credential. `duq-gateway healthcheck` SHALL exit with 0 when that request
returns 200 and with 1 otherwise. The gateway's port SHALL NOT be published on the host.

#### Scenario: Pipeline: Gateway health with both dependencies reachable
- **GIVEN** the gateway's health handler built with revision `R`, a database that answers its ping and a connected
  bus
- **WHEN** it serves `GET /health`
- **THEN** the status is 200 and the body is `{"version":"R","postgres":true,"nats":true}`

### Requirement: The owner is answered through the gateway
The gateway SHALL receive what arrives in the default channel, and the core SHALL send every answer, draft and
greeting to that channel through the gateway, by the bus requests `duq.channel.<name>.send` and
`duq.channel.<name>.draft`. What the owner and a stranger observe in the channel SHALL be what they observed when the
core ran the channel.

#### Scenario: The owner is answered through the gateway
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner sends `Reply with the single word: pong`
- **THEN** the owner sees the draft of the answer and receives a message whose text contains `pong`
- **AND** the journal holds that turn's events, the last one `answer.delivered`
- **AND** the log of the service `gateway` holds the receipt of the message, and the log of the service `duq` holds
  no line of the Telegram adapter

#### Scenario: A stranger is answered by the gateway
- **WHEN** a user who is not the owner sends `hello` to the bot in a private chat
- **THEN** the user receives `This is a private assistant. It does not talk to strangers.`, the journal holds no new
  row, and the inbox holds no new message

#### Scenario: Pipeline: A failed send returns its error to the core
- **GIVEN** the gateway's responder on a channel that fails every send with the error `boom`
- **WHEN** it answers a send request, and the core's channel is given that reply
- **THEN** the reply carries the header `Duq-Error` with `boom`, and the core's send fails with an error that
  contains `boom`

#### Scenario: Pipeline: A draft the channel puts off is not an error of the turn
- **GIVEN** the gateway's responder on a channel that answers a draft with `channel.ErrDraftLater`
- **WHEN** it answers a draft request, and the core's channel is given that reply
- **THEN** the reply has `later` true and no `Duq-Error`, and the core's channel returns `channel.ErrDraftLater`

### Requirement: A stopped gateway fails the turn and loses no message
While the gateway is not running, a turn whose answer cannot be sent SHALL fail as a turn with an unsent answer
fails. A message the owner sends while the gateway is not running SHALL be answered after the gateway starts.

#### Scenario: A stopped gateway fails the turn and keeps the next message
- **GIVEN** the production installation
- **WHEN** `docker compose stop gateway` is run, the owner sends `are you there`, and `docker compose start gateway`
  is run
- **THEN** the owner receives one answer to `are you there` after the gateway started

#### Scenario: Pipeline: A send without a gateway fails
- **GIVEN** the core's channel on a bus request that fails with the bus's error of no responders
- **WHEN** the core sends a text
- **THEN** the send fails with that error

### Requirement: Secrets are sealed in the database
The gateway SHALL keep every secret in the table `secrets`, one row per secret, the value sealed with
XChaCha20-Poly1305 under `DUQ_GATEWAY_STORE_KEY`, with a fresh random nonce for each write and the row's name as
additional data. A row that the key does not open SHALL fail its reader with an error that names
`DUQ_GATEWAY_STORE_KEY`. No log line, error text or command output SHALL hold a secret's value.

#### Scenario: The store holds no readable token
- **GIVEN** the production installation
- **WHEN** the table `secrets` is read with `psql`
- **THEN** it holds the row `channel/telegram`, and its column `sealed` does not contain the bot's token

#### Scenario: Pipeline: A value is read back and is not stored readable
- **WHEN** the value `s3cret-value` is sealed for the name `channel/x` and opened for that name
- **THEN** the opened value is `s3cret-value`, the sealed bytes do not contain it, and sealing it twice gives
  different bytes

#### Scenario: Pipeline: A sealed value does not open under another name
- **GIVEN** a value sealed for the name `channel/x`
- **WHEN** it is opened for the name `channel/y`
- **THEN** opening fails with an error that names `DUQ_GATEWAY_STORE_KEY`

#### Scenario: Pipeline: Another key does not open the store
- **GIVEN** a value sealed under one key
- **WHEN** it is opened under another key
- **THEN** opening fails with an error that names `DUQ_GATEWAY_STORE_KEY`

### Requirement: The channel's credential is kept in the store
The credential of the default channel SHALL be kept in the store of secrets under `channel/<adapter name>` and
nowhere else: not in `.env`, not in a file, not in the environment of any container. A gateway started without it
SHALL write `duq-gateway: the channel <name> has no credential; run the install command on the server` and exit with
code 1.

#### Scenario: The core holds no key of a channel
- **GIVEN** the production installation
- **WHEN** `docker compose exec duq env` is run, and `.env` is read
- **THEN** neither holds `DUQ_TELEGRAM_BOT_TOKEN` or `DUQ_GATEWAY_STORE_KEY` in the core's environment, and `.env`
  holds no `DUQ_TELEGRAM_BOT_TOKEN`

#### Scenario: Pipeline: Gateway without a credential does not start
- **GIVEN** a store without a credential of the default channel
- **WHEN** the gateway opens its channel
- **THEN** it fails with `the channel telegram has no credential; run the install command on the server`

### Requirement: The credential is kept by a command of the gateway
`duq-gateway credential` SHALL read the credential from standard input to its end, cut one trailing line break, and
keep it; an empty value SHALL be refused with `duq-gateway: the credential is empty` and the exit code 1.
`duq-gateway credential --status` SHALL exit with 0 when the credential is kept, with 1 and no output when it is not,
and with 2 and one line `duq-gateway: <error>` when it cannot tell.

#### Scenario: Pipeline: Credential status and keeping
- **GIVEN** a store without a credential
- **WHEN** `duq-gateway credential --status` runs, then `duq-gateway credential` with `abc` and a line break on
  standard input, then the status again
- **THEN** the statuses are 1 with no output, then 0, and the store holds `abc` under the default channel's name

#### Scenario: Pipeline: Empty credential is refused
- **WHEN** `duq-gateway credential` runs with an empty standard input
- **THEN** it exits with 1 and standard error is `duq-gateway: the credential is empty`, and the store holds nothing

#### Scenario: Pipeline: Credential status of a store that fails
- **GIVEN** a store whose reads fail
- **WHEN** `duq-gateway credential --status` runs
- **THEN** it exits with 2 and standard error is one line that starts with `duq-gateway: `

### Requirement: An installation with the token in its configuration is upgraded without a question
When the store holds no credential of the default channel and the existing `.env` holds the adapter's credential
variable, the installer SHALL keep that value in the store without asking and SHALL write `.env` without the
variable.

#### Scenario: Deployment moves the bot token into the store
- **GIVEN** the production installation whose `.env` holds `DUQ_TELEGRAM_BOT_TOKEN`
- **WHEN** the pipeline deploys this change, without a terminal
- **THEN** the deployment succeeds, `.env` holds `DUQ_GATEWAY_STORE_KEY` and no `DUQ_TELEGRAM_BOT_TOKEN`, and the
  table `secrets` holds the row `channel/telegram`
- **AND** the owner's next message `hello` is answered

#### Scenario: Pipeline: The credential of an older configuration is not asked
- **GIVEN** a store without a credential, and an existing `.env` that holds the credential variable of the default
  channel
- **WHEN** the installer runs with an empty standard input
- **THEN** it asks nothing, has handed that value to `duq-gateway credential`, and the written `.env` does not hold
  the variable

### Requirement: Only the gateway is given the store key and the channel's variables
`deploy/compose.yaml` SHALL give `DUQ_GATEWAY_STORE_KEY` and the variables of a channel to the service `gateway` only.
The core's program SHALL NOT link a channel adapter or the adapter of the store.

#### Scenario: Pipeline: The core's container is given no key
- **WHEN** the embedded `compose.yaml` is parsed
- **THEN** the environment of the service `duq` names no variable that starts with `DUQ_TELEGRAM_` and no
  `DUQ_GATEWAY_STORE_KEY`, and the service `gateway` names both

#### Scenario: Pipeline: The core imports neither a channel adapter nor the store's adapter
- **WHEN** the linter checks a file of `cmd/duq` that imports `internal/channel/registry` or
  `internal/secrets/postgres`
- **THEN** it fails
