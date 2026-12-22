## ADDED Requirements

### Requirement: The port channel has one contract suite

`internal/channel/channeltest` SHALL offer `Contract`, one suite of what the port `channel` promises the
application. It SHALL run each case on a new channel an opener returns with the platform's side of it: what
delivers an arrival, refuses sends for good, lets sends not arrive, and tells the messages posted and their buttons.
The suite SHALL name no adapter and no platform.

#### Scenario: Pipeline: The channel in memory keeps the contract
- **WHEN** `channeltest.Contract` runs in the tests of `internal/channel/channeltest` on the channel in memory, as
  a plain channel and with approvals, choices and drafts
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
an arrival, refuses sends for good with a text, lets sends not arrive, and tells the messages it took and the
labels of the buttons under each. It SHALL still import the standard library and `internal/channel` only.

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
