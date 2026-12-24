# channels-one-path Specification

## Purpose
Duq answers in every channel its owner has added, each through the one intake, the one journal and the one runner.

## Requirements

### Requirement: The core runs every added channel
A registered messenger channel SHALL be added when the store of secrets keeps its credential under `channel/<name>` and the owner has an account in it. The core SHALL build every added messenger channel through its adapter, have its platform accept its credential, and run all of them. When `DUQ_VOICE_ADDR` is configured, `cmd/duq` SHALL also wire the built-in `node` channel (`internal/channel/node`) directly without requiring a secret in `secrets` or a row in `channel_accounts`.

#### Scenario: The owner talks to Duq as before
- **GIVEN** the production installation, where `telegram` alone is added
- **WHEN** the owner sends `hello`, and then asks for a tool with consequences and approves its card
- **THEN** each is answered in the same chat, and the tool runs once

#### Scenario: Pipeline: The core is given every added channel
- **GIVEN** the core's function with three channel adapters given by the test, `one`, `two` and `three`, the
  default channel `one`, the credentials of `one` and `two` kept, and an owner with accounts in `one`, `two` and
  `three`
- **WHEN** the core starts
- **THEN** it receives from `one` and `two`, and `three` was not built

#### Scenario: Pipeline: A channel without an account of the owner is not run
- **GIVEN** the same adapters, the credentials of `one` and `two` kept, and an owner with an account in `one` alone
- **WHEN** the core starts
- **THEN** it receives from `one` alone

#### Scenario: Pipeline: Node channel runs without channel_accounts or secrets
- **GIVEN** `internal/channel/node` wired into `agent.Parts.Channels`
- **WHEN** `Enqueue` submits a task for node `laptop`
- **THEN** `intake` resolves the sender directly to the owner without querying `channel_accounts` and appends `input.received` with `channel: "node"` and `node: "laptop"`

### Requirement: An added channel that does not start stops the core

An added channel that cannot be built, or whose credential its platform refuses, SHALL stop the core with an error
that names the channel, as the default channel does. The core SHALL NOT run without a channel that is added.

#### Scenario: Pipeline: An added channel its platform refuses stops the core
- **GIVEN** the added channels `one` and `two`, where the check of `two` fails with `boom`
- **WHEN** the core starts
- **THEN** it exits with 1 and one line that holds `boom`, and receives from no channel

### Requirement: Every channel goes the one path

A message of the owner in any channel the core runs SHALL pass the one intake into the one journal, in the order
the messages arrived, and SHALL be answered by one turn in the channel and at the address it came from. The
application SHALL hold no queue, journal or runner per channel.

#### Scenario: Pipeline: Two channels are one queue
- **GIVEN** the agent with the channels in memory `one` and `two`, the default channel `one`, and an owner with an
  account in each
- **WHEN** the owner sends `first` in `two`, and then `second` in `one`
- **THEN** the journal holds the `input.received` of `first` before that of `second`, each with the name of its
  channel
- **AND** the answer to `first` is sent in `two` and the answer to `second` in `one`, each once, in that order

### Requirement: Approvals and the greeting are the default channel's

The core SHALL show the card of an approval, greet the owner on a version and tell a notice in the default channel,
at the address of the owner's account in it, whatever channel the turn came from. It SHALL close a card through the
channel its `approval.requested` names, so a card shown before the installation was given another default channel
loses its buttons where it was shown.

#### Scenario: Pipeline: A turn of another channel shows its card in the default channel
- **GIVEN** the agent with the channels in memory `one` and `two`, the default channel `one`
- **WHEN** the owner asks in `two` for a tool with consequences
- **THEN** the card is sent in `one`, at the address of the owner's account in `one`, and the answer in `two`

#### Scenario: Pipeline: A card is closed in the channel it was shown in
- **GIVEN** a journal with an approval shown in `one` and not decided, and an agent started on it with the channels
  `one` and `two` and the default channel `two`
- **WHEN** the owner presses `Approve` on the card in `one`
- **THEN** the buttons are removed in `one`, at the card's address, and `two` is asked nothing of the card

### Requirement: Adding a channel is one adapter

A new channel SHALL take one package under `internal/channel` that implements the port, passes the contract of the
port by its one test and declares its `adapter.Adapter`, one line of `registry.Adapters`, and one strict import rule
of that package in `.golangci.yaml`. It SHALL take no change of `internal/agent`, of `internal/command`, or of
`cmd/duq`: the composition root names no channel adapter and reaches the channels through the registry alone.

#### Scenario: Pipeline: The core's composition root names no channel adapter
- **WHEN** a file of `cmd/duq` or of `internal/agent` imports a package of a channel adapter
- **THEN** the linter refuses it

#### Scenario: Pipeline: The core runs a channel it was given by the registry alone
- **GIVEN** the core's function with a registry of the test that holds the channels in memory `one` and `two`, both
  added
- **WHEN** the owner sends `hello` in `two`
- **THEN** the answer is sent in `two`, and `one` is sent nothing

### Requirement: What channels-one-path stores

The capability SHALL store nothing of its own: no table, row, secret or variable. Which channels are added SHALL be
read at each start from the secrets `channel/<name>` and the owner's accounts. The default channel SHALL stay the
one value `DUQ_DEFAULT_CHANNEL` of `.env`, which the installer writes and the core is started with.

#### Scenario: Pipeline: The channels of a start follow from the store alone
- **GIVEN** the core's function with the channel adapters `one` and `two`, the default channel `one`, an owner with
  accounts in both, and the credential of `one` alone kept
- **WHEN** the core starts, is stopped, the credential of `two` is kept, and the core starts again
- **THEN** the first core built `one` alone, and the second built `one` and `two`

### Requirement: The commands of the core are the menu of a channel

At its start the core SHALL make the commands it answers by itself, each with its name and the line that says what
it does, in the order the composition root gives them, all the commands every channel with a menu of commands
offers; a channel without a menu SHALL be asked nothing. A command the core does not answer SHALL NOT stay in the
menu. A menu the platform does not take SHALL stop the start with the error
`the menu of the channel <name>: <the platform's error>`.

#### Scenario: The bot's menu shows the commands of the core and no other
- **GIVEN** the production installation, whose bot showed `/approve` and `/pair` in its menu
- **WHEN** the core has started and the owner opens the menu of the bot in Telegram
- **THEN** the menu shows `/connect`, `/connectors`, `/key` and `/engine`, each with its line, and neither
  `/approve` nor `/pair`

#### Scenario: Pipeline: The start shows the commands of the core in a channel with a menu
- **GIVEN** an agent with the commands `probe` and `engine` and a channel in memory with a menu
- **WHEN** the agent starts
- **THEN** the channel offers `probe` and `engine`, in that order, each with its description, and nothing else

#### Scenario: Pipeline: A menu the platform does not take stops the start
- **GIVEN** an agent with a channel in memory `example` with a menu, whose platform fails every call with `E`
- **WHEN** the agent starts
- **THEN** the start fails with `the menu of the channel example: E`
