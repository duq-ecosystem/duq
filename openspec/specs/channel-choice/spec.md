# channel-choice Specification

## Purpose

The installer asks which channel Duq talks in, and every question and text of a platform comes from that
platform's channel adapter; nothing outside the adapter and the configuration names a platform.

## Requirements

### Requirement: The installer offers the channels that implement the pairing
Without a default channel the installer SHALL ask for it first, before any other question, offering every registered
channel adapter that declares its pairing, by its name and its one-line description: on a terminal as the menu
`Channel`, otherwise as a list by number with the question `Channel [1-<n>]: `. It SHALL ask also when one channel is
offered. An adapter that declares no pairing SHALL NOT be offered.

#### Scenario: The installer asks for the channel
- **GIVEN** a clean installation by the install command of `README.md` on a terminal
- **WHEN** the installer starts
- **THEN** its first question is the menu `Channel` with `telegram — Telegram bot, a token from @BotFather`

#### Scenario: Pipeline: The channel menu offers the adapters that implement the pairing
- **GIVEN** the registered channel adapters
- **WHEN** the installer needs the default channel
- **THEN** it offers exactly the adapters that declare a pairing, in the order of their names, each with its description

#### Scenario: Pipeline: The channel is the first question
- **GIVEN** `duq install` without a terminal in an empty install directory
- **WHEN** it starts
- **THEN** it prints `1) <name>` for each offered channel and then `Channel [1-<n>]: `, before any other question

### Requirement: The chosen channel is the default channel
The installer SHALL write the name of the chosen channel into `DUQ_DEFAULT_CHANNEL`. A default channel kept in `.env` or
given in the environment SHALL NOT be asked.

#### Scenario: Pipeline: The answer is the default channel
- **WHEN** the installer needs the default channel and `1` is entered
- **THEN** `.env` holds `DUQ_DEFAULT_CHANNEL=<the first offered name>`

#### Scenario: The production configuration names the chosen channel
- **GIVEN** a clean installation where `telegram` was chosen
- **THEN** `.env` holds `DUQ_DEFAULT_CHANNEL=telegram`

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

### Requirement: The pairing and the closing line speak the channel's texts
`duq pair` SHALL show the link with the prompt the default channel's adapter declares and wait with its waiting line;
the installer SHALL close with the adapter's closing line when the run has paired the owner, and without it otherwise. The pairing of an old configuration SHALL use the variable
the adapter declares for its owner.

#### Scenario: Pipeline: The closing line is the chosen channel's
- **GIVEN** each offered channel in turn as the default channel
- **WHEN** the installer closes after it has paired the owner
- **THEN** the line under `Duq is installed.` is the adapter's closing line

#### Scenario: Pipeline: The old owner variable is the chosen channel's
- **GIVEN** each offered channel that declares an old owner variable, and an old `.env` that holds `42` in it
- **WHEN** the installer chooses the pairing command
- **THEN** it chooses `duq pair --external-id 42`

#### Scenario: The pairing in Telegram shows Telegram's texts
- **GIVEN** a clean installation where `telegram` was chosen
- **WHEN** the installer pairs the owner and closes
- **THEN** it has shown `Open this link in Telegram`, `Waiting for you in Telegram` and
  `It has written to you in Telegram.`

#### Scenario: Pipeline: A run that pairs no one closes without the channel's line
- **GIVEN** each offered channel in turn as the default channel, and an owner already paired
- **WHEN** the installer closes
- **THEN** nothing follows `Duq is installed.`

#### Scenario: A repeated install command says nothing of Telegram
- **GIVEN** the production installation with an owner
- **WHEN** the install command of `README.md` is run again
- **THEN** it ends with `Duq is installed.` and does not print `It has written to you in Telegram.`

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

### Requirement: Only the channel adapter names its platform
Outside the package of a channel adapter, the configuration (`deploy/`) and the tests that run the programs with a
configuration, no package SHALL name the platform or its variables; only the registry SHALL import a channel adapter.

#### Scenario: Pipeline: Only the registry imports the Telegram adapter
- **GIVEN** the import rules of `.golangci.yaml`
- **WHEN** the linter runs
- **THEN** a package other than `internal/channel/registry` that imports `internal/channel/telegram` fails it
