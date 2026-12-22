## REMOVED Requirements

### Requirement: The pairing and the closing line speak the channel's texts
**Reason**: its scenario `Pipeline: The closing line is the chosen channel's` demands a test that compares the
adapter's closing line with itself, and its sentence and scenario of an old owner variable describe a path the code
loses: every installation keeps its owner in the database.
**Migration**: the requirement `The pairing and the closing line are the channel's texts` keeps the texts and the
other scenarios; the closing line is seen on the production installation by `The pairing in Telegram shows
Telegram's texts`. An owner named only by a variable of an old `.env` is paired by `duq pair`.

## ADDED Requirements

### Requirement: The pairing and the closing line are the channel's texts
`duq pair` SHALL show the link with the prompt the default channel's adapter declares and wait with its waiting
line; the installer SHALL close with the adapter's closing line when the run has paired the owner, and without it
otherwise.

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

### Requirement: channel-choice is built of these packages
`internal/channel` SHALL hold only what the application asks of a channel and import the standard library alone,
without `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall`. `internal/channel/adapter`, what an adapter
declares to the composition root and the installer, imports it and is never imported by `internal/agent`.
`internal/channel/registry`, the adapters by name, imports `adapter` and every channel adapter; only `cmd/duq`
imports it.

#### Scenario: Pipeline: The linter holds the imports of the channel packages
- **WHEN** the linter runs
- **THEN** it refuses `net/http` in `internal/channel`, `internal/channel/adapter` in `internal/agent`, and
  `internal/channel/registry` in a package other than `cmd/duq`

### Requirement: The channel in memory is for tests
`internal/channel/channeltest` SHALL be one recording channel in memory: its `Receive` hands the test's messages,
presses and choices to the callback, a test switches on `Approvals`, `Choices`, `Drafts` and `Pairing` (the pairing
and the check of the credential), `Pair` names the person who sends a code, and one switch makes every call fail. It imports the standard library and `internal/channel`, and only test files import it. No test
declares another double of a channel.

#### Scenario: Pipeline: Working code that imports the channel in memory fails the linter
- **WHEN** the linter runs
- **THEN** an import of `internal/channel/channeltest` in a file that is not a test fails it

### Requirement: The port Channel
`internal/channel` SHALL declare the port `Channel`: its name; `Receive`, which hands every arrival to the
application's callback until the context ends; and `Send`, which posts a text to an address. `Receive` confirms a message to the platform only after `accept` returned nil, ends with `accept`'s error, and
returns nil when `ctx` ends.

#### Scenario: Pipeline: A press the application did not accept is not confirmed to the platform
- **GIVEN** a channel whose `accept` returns an error for a press
- **WHEN** `Receive` hands the press over
- **THEN** `Receive` ends with that error, and the press is neither acknowledged nor confirmed

### Requirement: The value Inbound
`internal/channel` SHALL declare `Inbound`, what arrives from a channel. Its identifier is unique within the
channel. `Command` is the name of the command the message begins with, without the slash and the bot's name, cut by
the adapter as its platform marks it; `Words` are the words after it. `Press` is an `ApprovalPress` or a
`ChoicePress`, chosen where the adapter builds the value, and nil for a message of text.

#### Scenario: Pipeline: The adapter cuts a command's name and its words
- **WHEN** the platform delivers `/engine@duq_bot native` marked as a command
- **THEN** the channel hands over `Command` `engine` and `Words` `native`

### Requirement: The port Drafts
`internal/channel` SHALL declare the port `Drafts`, whose `Draft` shows a draft, its text and its thinking, in place
of the last draft of the same identifier at an address, and the error `ErrDraftLater`. `Draft` returns `ErrDraftLater`, having shown nothing, when the
platform's limits allow no draft now.

#### Scenario: Pipeline: A draft the platform's limits do not allow is ErrDraftLater
- **GIVEN** a channel whose limit of drafts is reached
- **WHEN** `Draft` is called
- **THEN** it returns `ErrDraftLater` and calls the platform with nothing

### Requirement: The port Approvals
`internal/channel` SHALL declare the port `Approvals`: `SendApproval` sends a card (`ApprovalCard`: the approval's
identifier, the tool, its description and its arguments) and returns the identifier of the message it is;
`ResolveApproval` removes the buttons of that message. A press on a card arrives as an `ApprovalPress`, the approval's
identifier and whether it was approved. `ResolveApproval` of a card whose buttons are already removed returns nil. The port names no outcome of a decision.

#### Scenario: Pipeline: A card resolved twice is resolved
- **GIVEN** a card whose buttons the platform has already removed
- **WHEN** `ResolveApproval` is called for it
- **THEN** it returns nil

### Requirement: The port Choices
`internal/channel` SHALL declare the port `Choices`, whose `SendChoices` takes an address, a text and choices, each
an identifier and a label. `SendChoices` delivers `text` as `Send` does, with one button per choice under it; a press arrives as
`Inbound.Press`, a `ChoicePress` with the choice's `ID`.

#### Scenario: Pipeline: A pressed choice arrives with the identifier it was sent with
- **GIVEN** a text sent by `SendChoices` with the choice `engine:native`
- **WHEN** its button is pressed
- **THEN** `Receive` hands over an `Inbound` whose `Press` is the `ChoicePress` `engine:native`

### Requirement: The port Pairing
`internal/channel` SHALL declare the port `Pairing`. `Link` returns the address a person opens to send a code.
`Paired` waits for the first private message that carries the code, confirms it and every message before it to the
platform, and returns its sender (`Peer`: the sender's identifier in the channel, the address and the name); a failed call ends it with
the call's error.

#### Scenario: Pipeline: The message that carries the code is confirmed before its sender is returned
- **GIVEN** a channel whose platform delivers a private message with the code
- **WHEN** `Paired` is called with that code
- **THEN** it asks the platform for one update past that message, and returns the sender with the chat as the address

### Requirement: The declaration of a channel adapter
`internal/channel/adapter` SHALL declare `Adapter`, whose `New` builds a channel that is also a `channel.Pairing`
and checks its credential, from the adapter's variables and its kept credential, without a call to the platform; its
error names the variable or the credential. `Check` returns an error that names the credential the platform
refuses; the application never calls it. `Install` is nil for an adapter the installer does not offer.

#### Scenario: Pipeline: An adapter builds its channel without a call to the platform
- **GIVEN** an adapter built with a transport that fails every request
- **WHEN** its `New` is given its variables and a credential
- **THEN** it returns the channel, and the transport was asked nothing

### Requirement: What an adapter declares to the installer
`internal/channel/adapter` SHALL declare `Install`, an adapter's description in the installer's menu, its
`Credential` and its `Texts` (the prompt of the link, the waiting line and the closing line). `Credential` names the
variable the credential is read from, the question's title, description and prompt, and its `Check`, which returns
the line to show for a refused answer, or an error when it cannot tell, asked through the adapter's transport.

#### Scenario: Pipeline: The check of a credential the platform cannot be asked about is an error
- **GIVEN** an adapter built with a transport that fails every request
- **WHEN** its `Check` is given an answer
- **THEN** it returns an error and no line

#### Scenario: Pipeline: The check names an absent variable once
- **GIVEN** a lookup of the configuration that holds no variable
- **WHEN** an adapter's `Check` is given an answer
- **THEN** it returns an error that names the variable of the platform's address once, and no line

### Requirement: The registry of channel adapters
`internal/channel/registry` SHALL offer `Adapters`, the adapters by name, the one place an adapter is added, by one
line; and `Get`, the adapter of a name, whose error for another name is
`no channel adapter named "<name>"`. It holds nothing else.

#### Scenario: Pipeline: The installer is given the adapters as values
- **GIVEN** the installer's options with two channel adapters given by the test, one without `Install`
- **WHEN** the installer needs the default channel
- **THEN** it offers the one that declares `Install`, and imports no registry

### Requirement: What channel-choice stores
The capability SHALL store two facts and declare no table: the name of the chosen channel, the line
`DUQ_DEFAULT_CHANNEL` of `.env`; and the channel's credential, the secret `channel/<adapter>` of the store of
secrets (`secrets`), named by `secrets.Channel(adapter)` alone. The adapters and their texts are code.

#### Scenario: The channel's credential is not asked again after a restart
- **GIVEN** the production installation
- **WHEN** the stack is restarted and the owner sends `hello`
- **THEN** Duq answers in the same chat, and nothing asked for the token

### Requirement: The configuration of channel-choice
`DUQ_DEFAULT_CHANNEL` SHALL be the name of a registered channel adapter, a string without a default in code. The
core and `duq pair` refuse a missing or empty one with an error that names it, and a name of no adapter with
`DUQ_DEFAULT_CHANNEL: no channel adapter named "<name>"`, the registry's error. The variable an adapter's `Credential.Variable`
names is read from the installer's environment only and is never written to `.env`.

#### Scenario: Pipeline: A core without DUQ_DEFAULT_CHANNEL names the variable
- **WHEN** the core starts without `DUQ_DEFAULT_CHANNEL`
- **THEN** it exits with 1 and one line that names `DUQ_DEFAULT_CHANNEL`

### Requirement: The libraries of channel-choice
`internal/channel`, `internal/channel/adapter` and `internal/channel/registry` SHALL use the standard library alone;
`internal/channel/channeltest`, a `<port>test` package, has a strict import rule of its own, the standard library and
`internal/channel` (`A-3`). The registry is a map written by hand: an
adapter is a package of this repository, and there is no plugin format (`A-17`).

#### Scenario: Pipeline: A third-party import in a channel package without a platform fails the linter
- **WHEN** the linter runs
- **THEN** an import outside the standard library and this repository in one of those three packages fails it
