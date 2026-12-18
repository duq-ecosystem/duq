## MODIFIED Requirements

### Requirement: The pairing and the closing line speak the channel's texts
`duq-gateway pair` SHALL show the link with the prompt the default channel's adapter declares and wait with its waiting line;
the installer SHALL close with the adapter's closing line. The pairing of an old configuration SHALL use the variable
the adapter declares for its owner.

#### Scenario: Pipeline: The closing line is the chosen channel's
- **GIVEN** each offered channel in turn as the default channel
- **WHEN** the installer closes
- **THEN** the line under `Duq is installed.` is the adapter's closing line

#### Scenario: Pipeline: The old owner variable is the chosen channel's
- **GIVEN** each offered channel that declares an old owner variable, and an old `.env` that holds `42` in it
- **WHEN** the installer chooses the pairing command
- **THEN** it chooses `duq-gateway pair --external-id 42`

#### Scenario: The pairing in Telegram shows Telegram's texts
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** the installer pairs the owner and closes
- **THEN** it has shown `Open this link in Telegram`, `Waiting for you in Telegram` and
  `It has written to you in Telegram.`

### Requirement: The core runs the default channel by its adapter
The gateway and `duq-gateway pair` SHALL build the channel that `DUQ_DEFAULT_CHANNEL` names through the registry of
channel adapters, from that adapter's variables and its kept credential, and SHALL refuse to start when a variable is
missing, naming it. At its start the gateway SHALL check that the platform accepts the credential. A channel that
cannot pair the owner SHALL be refused with `DUQ_DEFAULT_CHANNEL: the channel <name> cannot pair the owner`. The core
SHALL build no channel adapter.

#### Scenario: Pipeline: A missing variable of the default channel stops the core
- **GIVEN** the gateway's configuration without a variable of the default channel's adapter
- **WHEN** the gateway starts
- **THEN** it exits with 1 and one line `duq-gateway: <the variable>: …`

#### Scenario: The core answers in the chosen channel
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** the owner sends `hello` to the bot
- **THEN** Duq answers in the same chat

### Requirement: The channel adapter declares its credential question
The installer SHALL ask for the chosen channel's credential with its adapter's question, check the answer with its
adapter's check, show the check's line for a refused answer and ask again, and hand the accepted answer to
`duq-gateway credential`. It SHALL ask only when the store of secrets holds no credential of the channel and neither
the existing `.env` nor the installer's environment holds the adapter's variable. `.env` SHALL hold no credential.

#### Scenario: Pipeline: The credential of the chosen channel is asked with its own question
- **GIVEN** each offered channel in turn, and a store without its credential
- **WHEN** the installer without a terminal has chosen it and needs its credential
- **THEN** it asks with the adapter's prompt, and hands the answer to `duq-gateway credential` on standard input

#### Scenario: The Telegram token is asked after the channel
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** a token Telegram refuses is entered, and then the bot's token
- **THEN** the field `Telegram bot token` shows `Telegram refused this token.`, `.env` holds no
  `DUQ_TELEGRAM_BOT_TOKEN`, and the owner's first message is answered
