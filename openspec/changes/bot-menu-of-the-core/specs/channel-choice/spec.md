## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: The channel in memory is for tests
`internal/channel/channeltest` SHALL be one recording channel in memory: its `Receive` hands the test's messages,
presses and choices to the callback, a test switches on `Approvals`, `Choices`, `Drafts`, `Menu` and `Pairing` (the
pairing and the check of the credential), `Pair` names the person who sends a code, and one switch makes every call
fail. It imports the standard library and `internal/channel`, and only test files import it. No test
declares another double of a channel.

#### Scenario: Pipeline: Working code that imports the channel in memory fails the linter
- **WHEN** the linter runs
- **THEN** an import of `internal/channel/channeltest` in a file that is not a test fails it

### Requirement: The port channel has one contract suite

`internal/channel/channeltest` SHALL offer `Contract`, one suite of what the port `channel` promises the
application. It SHALL run each case on a new channel an opener returns with the platform's side of it: what
delivers an arrival, refuses sends for good, lets sends not arrive, and tells the messages posted, their buttons
and the commands offered. The suite SHALL name no adapter and no platform.

#### Scenario: Pipeline: The channel in memory keeps the contract
- **WHEN** `channeltest.Contract` runs in the tests of `internal/channel/channeltest` on the channel in memory, as
  a plain channel and with approvals, choices, drafts and a menu
- **THEN** every case passes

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
