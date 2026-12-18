## MODIFIED Requirements

### Requirement: The core runs the default channel by its adapter
The core and `duq pair` SHALL build the channel that `DUQ_DEFAULT_CHANNEL` names through the registry of channel
adapters, from that adapter's variables and its kept credential, and SHALL refuse to start when one of them is missing, with an error that
names it. At its start the core SHALL check that the platform accepts the channel's credential. `duq pair` SHALL refuse
a channel that cannot pair the owner with `DUQ_DEFAULT_CHANNEL: the channel <name> cannot pair the owner`.

#### Scenario: Pipeline: A missing variable of the default channel stops the core
- **GIVEN** the core's configuration without a variable of the default channel's adapter
- **WHEN** the core starts
- **THEN** it exits with 1 and one line `duq: <the variable>: …`

#### Scenario: The core answers in the chosen channel
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** the owner sends `hello` to the bot
- **THEN** Duq answers in the same chat

### Requirement: The channel adapter declares its credential question
The installer SHALL ask for the chosen channel's credential with its adapter's question, check the answer with its
adapter's check, show the check's line for a refused answer and ask again, and hand the accepted answer to
`duq credential`. It SHALL ask only when the store of secrets holds no credential the platform accepts and the
installer's environment does not hold the adapter's variable. `.env` SHALL hold no credential.

#### Scenario: Pipeline: The credential of the chosen channel is asked with its own question
- **GIVEN** each offered channel in turn, and a store without its credential
- **WHEN** the installer without a terminal has chosen it and needs its credential
- **THEN** it asks with the adapter's prompt, and hands the answer to `duq credential` on standard input

#### Scenario: The Telegram token is asked after the channel
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** a token Telegram refuses is entered, and then the bot's token
- **THEN** the field `Telegram bot token` shows `Telegram refused this token.`, `.env` holds no
  `DUQ_TELEGRAM_BOT_TOKEN`, and the owner's first message is answered
