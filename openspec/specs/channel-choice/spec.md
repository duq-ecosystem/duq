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

### Requirement: The channel adapter gives the texts of the pairing and the closing line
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
presses and choices to the callback, a test switches on `Approvals`, `Choices`, `Drafts`, `Menu` and `Pairing` (the
pairing and the check of the credential), `Pair` names the person who sends a code, and one switch makes every call
fail. It imports the standard library and `internal/channel`, and only test files import it. No test
declares another double of a channel.

#### Scenario: Pipeline: Working code that imports the channel in memory fails the linter
- **WHEN** the linter runs
- **THEN** an import of `internal/channel/channeltest` in a file that is not a test fails it

### Requirement: The port Channel
`internal/channel` SHALL declare the port `Channel`: its name; `Receive`, which hands every arrival to the
application's callback, confirms a message to the platform only after `accept` returned nil, ends with `accept`'s
error, and returns the error of `ctx` when `ctx` ends; and `Send`, which posts one message of a text to an address.
An error of `Send` that is `channel.ErrRefused` SHALL be a message refused for good; any other error of it, a
message that did not arrive.

#### Scenario: Pipeline: A press the application did not accept is not confirmed to the platform
- **GIVEN** a channel whose `accept` returns an error for a press
- **WHEN** `Receive` hands the press over
- **THEN** `Receive` ends with that error, and the press is neither acknowledged nor confirmed

#### Scenario: Pipeline: A send Telegram will never take is refused for good, and any other failed send did not arrive
- **GIVEN** a Telegram channel talking to a transport of the test
- **WHEN** `Send` is answered with `400`, with `403`, or is called with the address `abc`; and when it is answered
  with `429`, with `502`, or cannot reach Telegram
- **THEN** its error is `channel.ErrRefused` in the first three cases and is not in the last three

### Requirement: The value Inbound
`internal/channel` SHALL declare `Inbound`, what arrives from a channel. Its identifier is the platform's own, of
the message or the press, unique in the channel for good, never a number of the delivery. `Command` is the name
of the command the message begins with, without the slash and the bot's name, cut by the adapter as its platform
marks it; `Words`, the words after it. `Press` is an `ApprovalPress` or a `ChoicePress`, chosen where the
adapter builds the value, and nil for a text message.

#### Scenario: Pipeline: The adapter cuts a command's name and its words
- **WHEN** the platform delivers `/engine@duq_bot native` marked as a command
- **THEN** the channel hands over `Command` `engine` and `Words` `native`

#### Scenario: Pipeline: A press is handed over under the identifier of its callback query
- **WHEN** `Receive` takes update `55`, a private `callback_query` with the identifier `q9` pressing `Approve` on
  `7-1`
- **THEN** it hands over an `Inbound` whose identifier is `press/q9`

### Requirement: The port Approvals
`internal/channel` SHALL declare the port `Approvals`. `SendApproval` sends an `ApprovalCard` (the approval's
identifier, tool, description and arguments) as one message and returns its identifier; `ResolveApproval` removes
its buttons, and returns nil if already removed. A press arrives as an `ApprovalPress`: the identifier, and whether
approved. An approval's identifier holds no `:`; an adapter may rely on it. Both buttons' words are the adapter's;
the port names no decision's outcome.

#### Scenario: Pipeline: A card resolved twice is resolved
- **GIVEN** a card whose buttons the platform has already removed
- **WHEN** `ResolveApproval` is called for it
- **THEN** it returns nil

### Requirement: The port Choices
`internal/channel` SHALL declare the port `Choices`, whose `SendChoices` takes an address, a text and choices, each
an identifier and a label. `SendChoices` delivers `text` as one message, with one button per choice under it; a press
arrives as `Inbound.Press`, a `ChoicePress` with the choice's `ID`.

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
line; and `Get`, the adapter of a name, which answers by `Named` of `internal/channel/adapter`. It holds nothing
else.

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
`DUQ_DEFAULT_CHANNEL: unknown channel "<name>": one of <the names, sorted>`, the error of the one lookup. The
variable an adapter's `Credential.Variable` names is read from the installer's environment only and is never written
to `.env`.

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

### Requirement: Send posts one message of a text a call
`Send` of the port `Channel` SHALL post the message numbered `part`, from zero, of the messages the platform shows
the text as, and report whether the text has a later one. A part that is not a message of the text SHALL be an
error that is `channel.ErrRefused` and names the part and the count, and nothing is posted.

#### Scenario: Pipeline: A text of two messages is sent one message a call
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of forty lines of 1000 letters `a`
- **WHEN** `Send` is called with the part `0` and then with the part `1`
- **THEN** each call posts one `sendRichMessage`, the first reports a later message and the second none, and the
  Markdown of the two messages joined is the text

#### Scenario: Pipeline: A part outside the text is an error
- **GIVEN** a Telegram channel talking to a transport of the test, and a text of one message
- **WHEN** `Send` is called with the part `1`, or with the part `-1`
- **THEN** it returns the error `the platform refused the message: part <part> is not a message of a text of 1`,
  which is `channel.ErrRefused`, and posts nothing

### Requirement: The channel adapter of a name is looked up by one function

The adapter of a name SHALL be looked up by one function, `Named` of `internal/channel/adapter`, which `Get` of the
registry calls with the registry's map and the installer with the channels it is given. It SHALL refuse an unknown
name with `unknown channel "<name>": one of <the names, sorted>`.

#### Scenario: Pipeline: The lookup of an unknown channel names the channels there are

- **GIVEN** the adapters named `chat` and `voice`
- **WHEN** the adapter named `fax` is looked up among them
- **THEN** the error is `unknown channel "fax": one of chat, voice`

### Requirement: The port channel has one contract suite

`internal/channel/channeltest` SHALL offer `Contract`, one suite of what the port `channel` promises the
application. It SHALL run each case on a new channel an opener returns with the platform's side of it: what
delivers an arrival, refuses sends for good, lets sends not arrive, and tells the messages posted, their buttons
and the commands offered. The suite SHALL name no adapter and no platform.

#### Scenario: Pipeline: The channel in memory keeps the contract
- **WHEN** `channeltest.Contract` runs in the tests of `internal/channel/channeltest` on the channel in memory, as
  a plain channel and with approvals, choices, drafts and a menu
- **THEN** every case passes

### Requirement: The contract holds what Receive promises

The suite SHALL hold that a message of text, a command with its words, an approval press and a choice press are
handed to `accept` with the identifier, the sender, the address and every other field the platform's side
delivered, two arrivals under two identifiers; that an error of `accept` ends `Receive` with that error; and that
`Receive` whose context ends returns the context's error.

#### Scenario: Pipeline: An arrival that loses a field fails the suite
- **GIVEN** a channel of the test that wraps the channel in memory and hands every arrival over without its words
- **WHEN** the case of the arrivals runs on it against a recording `testing.TB`
- **THEN** the case fails and names the words of the command

### Requirement: The contract holds what Send promises

The suite SHALL hold that `Send` posts one message a call and reports whether the text has a later one; that a part
that is not a message of the text is `channel.ErrRefused` and posts nothing; that a send the platform refuses for
good is an error that is `channel.ErrRefused` and holds the platform's text, with nothing posted; and that a send
that did not arrive is an error that is not `channel.ErrRefused`.

#### Scenario: Pipeline: A channel that breaks a promise fails the suite
- **GIVEN** a channel of the test that wraps the channel in memory and returns a plain error for a refused send
- **WHEN** the case of the refused send runs on it against a recording `testing.TB`
- **THEN** the case fails and names `channel.ErrRefused`

### Requirement: The contract holds what the optional ports promise

Of a channel with `Drafts` the suite SHALL hold that a draft the platform does not show returns and the send after
it posts its message; with `Approvals`, that `SendApproval` returns the identifier of a posted message that has
buttons, and that after `ResolveApproval` it has none; with `Choices`, that `SendChoices` posts the text with one
button per choice and a press on one is handed over as the `ChoicePress` of its identifier. A channel without a
port SHALL have no case of it.

#### Scenario: Pipeline: The cases of an optional port run on the channels that offer it
- **WHEN** the suite runs on the plain channel in memory, and on the channel in memory with choices
- **THEN** the first runs no case of `Drafts`, `Approvals` or `Choices`, the second runs the cases of `Approvals`
  and `Choices`, and every case that ran passes

### Requirement: The channel in memory tells the platform's side of itself

The channel in memory of `internal/channel/channeltest` SHALL be the platform's side the contract asks: it delivers
an arrival, refuses sends for good with a text, lets sends not arrive, and tells the messages it took, the labels
of the buttons under each and the commands it offers. It SHALL still import the standard library and
`internal/channel` only.

#### Scenario: Pipeline: The channel in memory tells the buttons of what it took
- **WHEN** the channel in memory with choices sends a text with the choices `a` and `b`, and a card that is then
  resolved
- **THEN** its platform's side tells two posted messages, the first with the buttons `a` and `b`, the second with
  none

### Requirement: Every channel adapter keeps the contract of the port

The tests of every channel adapter's package SHALL run `channeltest.Contract` on the channel the adapter builds,
its calls to the platform going through the `http.RoundTripper` of the test, which answers as the platform's side
of the suite says. A new adapter SHALL add that one test with its package.

#### Scenario: Pipeline: The registered channel adapters keep the contract
- **WHEN** the unit tests run
- **THEN** the tests of the package of every adapter of `registry.Adapters` run `channeltest.Contract` on the
  channel that adapter builds through a transport of the test, every case passes, and no request left the process

### Requirement: The port Menu
`internal/channel` SHALL declare the port `Menu`, whose `SetMenu` takes commands, each a `Command`: a name, without
the slash, and a description. `SetMenu` makes the commands, in their order, all the commands the platform offers
people: what it offered before is replaced, and no command leaves it offering none. The Telegram adapter SHALL set
them by `setMyCommands` without a scope and without a language, and for no command call `deleteMyCommands` without
either.

#### Scenario: Pipeline: The bot's commands are set for every chat and every language
- **GIVEN** the Telegram channel, its calls recorded
- **WHEN** `SetMenu` is called with `engine` and `key` and their descriptions, and then with no command
- **THEN** Telegram is called `setMyCommands` with those two commands and neither `scope` nor `language_code`, and
  then `deleteMyCommands` with neither

#### Scenario: Pipeline: Commands Telegram refuses are an error of the menu
- **GIVEN** the Telegram channel, whose Bot API answers `setMyCommands` with 400 `Bad Request: BOT_COMMAND_INVALID`
- **WHEN** `SetMenu` is called
- **THEN** it returns an error that names `setMyCommands` and holds `Bad Request: BOT_COMMAND_INVALID`

### Requirement: The contract holds what the port Menu promises

Of a channel with `Menu` the suite SHALL hold that after `SetMenu` the platform offers the commands it was given,
in their order, and no other; that a second `SetMenu` replaces them; that `SetMenu` of no command leaves none; and
that none of them posts a message. A channel without `Menu` SHALL have no case of it.

#### Scenario: Pipeline: The case of the menu runs on the channels that offer it
- **WHEN** the suite runs on the channel in memory with choices, and on the channel in memory with a menu
- **THEN** the first runs no case of `Menu`, the second runs the cases of `Approvals` and `Menu`, and every case
  that ran passes

### Requirement: A draft of the port Drafts has no outcome
`internal/channel` SHALL declare the port `Drafts`, whose `Draft` shows a draft, its text and its thinking, in place
of the last draft of the same identifier at an address, and returns nothing. A draft is a convenience and has no
outcome: one the platform does not show, for its limits or for any failure, is the adapter's to log, and the answer
is sent all the same. The port declares no error of a draft.

#### Scenario: Pipeline: A draft the platform does not show leaves the turn its answer
- **GIVEN** an agent whose channel with drafts fails every call with an error
- **WHEN** the engine reports the text `Hi`, the channel stops failing, and the engine returns the answer `Hi`
- **THEN** the channel was asked for the first draft and for the draft of `Hi`, the turn does not fail, and the
  owner is sent `Hi`
