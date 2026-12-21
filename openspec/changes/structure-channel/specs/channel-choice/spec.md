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
`internal/channel` SHALL declare:

```go
type Channel interface {
	Name() string
	Receive(ctx context.Context, accept func(context.Context, Inbound) error) error
	Send(ctx context.Context, address, text string) error
	Check(ctx context.Context) error
}
```

`Receive` confirms a message to the platform only after `accept` returned nil, ends with `accept`'s error, and
returns nil when `ctx` ends. `Check` returns an error that names the credential the platform refuses.

#### Scenario: Pipeline: A press the application did not accept is not confirmed to the platform
- **GIVEN** a channel whose `accept` returns an error for a press
- **WHEN** `Receive` hands the press over
- **THEN** `Receive` ends with that error, and the press is neither acknowledged nor confirmed

### Requirement: The value Inbound
`internal/channel` SHALL declare:

```go
type Inbound struct {
	ID, Sender, Address, Text, Command string
	Words []string
	Press Press
}

type Press interface{ press() }
```

`Press` is the button press the arrival is, an `ApprovalPress` or a `ChoicePress`, the only two types that implement
`Press`, chosen once where the adapter builds the value; nil for a message of text. `ID` is unique within the channel. `Command` is the name of the command the message begins with, without the slash
and the bot's name, cut by the adapter as its platform marks it; `Words` are the words after it. A message without
text has an empty `Text`.

#### Scenario: Pipeline: The adapter cuts a command's name and its words
- **WHEN** the platform delivers `/engine@duq_bot native` marked as a command
- **THEN** the channel hands over `Command` `engine` and `Words` `native`

### Requirement: The port Drafts
`internal/channel` SHALL declare:

```go
type Draft struct{ Text, Thinking string }

type Drafts interface {
	Draft(ctx context.Context, address string, id int64, d Draft) error
}

var ErrDraftLater = errors.New("the platform allows no draft now")
```

`Draft` shows `d` in place of the last draft of `id`; it returns `ErrDraftLater`, having shown nothing, when the
platform's limits allow no draft now.

#### Scenario: Pipeline: A draft the platform's limits do not allow is ErrDraftLater
- **GIVEN** a channel whose limit of drafts is reached
- **WHEN** `Draft` is called
- **THEN** it returns `ErrDraftLater` and calls the platform with nothing

### Requirement: The port Approvals
`internal/channel` SHALL declare:

```go
type ApprovalCard struct{ ID, Tool, Description, Arguments string }

type ApprovalPress struct {
	ID       string
	Approved bool
}

type Approvals interface {
	SendApproval(ctx context.Context, address string, card ApprovalCard) (messageID string, err error)
	ResolveApproval(ctx context.Context, address, messageID string) error
}
```

`ResolveApproval` of a card whose buttons are already removed returns nil. The port names no outcome of a decision.

#### Scenario: Pipeline: A card resolved twice is resolved
- **GIVEN** a card whose buttons the platform has already removed
- **WHEN** `ResolveApproval` is called for it
- **THEN** it returns nil

### Requirement: The port Choices
`internal/channel` SHALL declare:

```go
type Choice struct{ ID, Label string }

type ChoicePress struct{ ID string }

type Choices interface {
	SendChoices(ctx context.Context, address, text string, choices []Choice) error
}
```

`SendChoices` delivers `text` as `Send` does, with one button per choice under it; a press arrives as
`Inbound.Press`, a `ChoicePress` with the choice's `ID`.

#### Scenario: Pipeline: A pressed choice arrives with the identifier it was sent with
- **GIVEN** a text sent by `SendChoices` with the choice `engine:native`
- **WHEN** its button is pressed
- **THEN** `Receive` hands over an `Inbound` whose `Press` is the `ChoicePress` `engine:native`

### Requirement: The port Pairing
`internal/channel` SHALL declare:

```go
type Peer struct{ ExternalID, Address, Name string }

type Pairing interface {
	Link(ctx context.Context, code string) (string, error)
	Paired(ctx context.Context, code string) (Peer, error)
}
```

`Link` returns the address a person opens to send `code`. `Paired` waits for the first private message that carries
`code`, confirms it and every message before it to the platform, and returns its sender; a failed call ends it with
the call's error.

#### Scenario: Pipeline: The message that carries the code is confirmed before its sender is returned
- **GIVEN** a channel whose platform delivers a private message with the code
- **WHEN** `Paired` is called with that code
- **THEN** it asks the platform for one update past that message, and returns the sender with the chat as the address

### Requirement: The declaration of a channel adapter
`internal/channel/adapter` SHALL declare:

```go
type Adapter struct {
	New func(lookup func(string) (string, bool), credential string,
		transport http.RoundTripper, log *slog.Logger) (Checked, error)
	Install *Install
}

type Checked interface {
	channel.Channel
	channel.Pairing
	Check(ctx context.Context) error
}
```

`New` builds the channel from the adapter's variables and its kept credential, without a call to the platform; its
error names the variable or the credential. Every channel an adapter builds pairs the owner, so the type says it and
no caller asserts it. `Install` is nil for an adapter the installer does not offer.

#### Scenario: Pipeline: An adapter builds its channel without a call to the platform
- **GIVEN** a transport that fails every request
- **WHEN** an adapter's `New` is given its variables and a credential
- **THEN** it returns the channel, and the transport was asked nothing

### Requirement: What an adapter declares to the installer
`internal/channel/adapter` SHALL declare `Install{Description string; Credential Credential; Texts Texts}`,
`Texts{Link, Waiting, Written string}` and `Credential{Variable, Title, Description, Prompt string; Check}`, where
`Check` is `func(ctx context.Context, answer string, lookup func(key string) (string, bool), transport
http.RoundTripper) (string, error)`: the line to show for a refused answer, or an error when it cannot tell.

#### Scenario: Pipeline: The check of a credential the platform cannot be asked about is an error
- **GIVEN** a transport that fails every request
- **WHEN** an adapter's `Check` is given an answer
- **THEN** it returns an error and no line

#### Scenario: Pipeline: The check names an absent variable once
- **GIVEN** a lookup of the configuration that holds no variable
- **WHEN** an adapter's `Check` is given an answer
- **THEN** it returns an error that names the variable of the platform's address once, and no line

### Requirement: The registry of channel adapters
`internal/channel/registry` SHALL offer `Adapters() map[string]adapter.Adapter`, the one place an adapter is added,
by one line; `Get(name string) (adapter.Adapter, error)`, whose error for another name is
`no channel adapter named "<name>"`; and `Names() []string`, sorted. It holds nothing else.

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
`DUQ_DEFAULT_CHANNEL: no channel named "<name>" is run by the core`. The variable an adapter's `Credential.Variable`
names is read from the installer's environment only and is never written to `.env`.

#### Scenario: Pipeline: A core without DUQ_DEFAULT_CHANNEL names the variable
- **WHEN** the core starts without `DUQ_DEFAULT_CHANNEL`
- **THEN** it exits with 1 and one line that names `DUQ_DEFAULT_CHANNEL`

### Requirement: The libraries of channel-choice
`internal/channel`, `internal/channel/adapter` and `internal/channel/registry` SHALL use the standard library alone;
`internal/channel/channeltest`, a `<port>test` package, has no import rule of its own (`A-3`). The registry is a map written by hand, sorted by `maps` and `slices`: an
adapter is a package of this repository, and there is no plugin format (`A-17`).

#### Scenario: Pipeline: A third-party import in a channel package without a platform fails the linter
- **WHEN** the linter runs
- **THEN** an import outside the standard library and this repository in one of those three packages fails it

### Requirement: The budget of channel-choice
The lines of working code (no blank line, no comment) and of tests SHALL be at most: `internal/channel` 58 and 0;
`internal/channel/adapter` 35 and 0; `internal/channel/registry` 18 and 0; `internal/channel/channeltest` 0 and 160,
the whole package counted as tests.

#### Scenario: Pipeline: The channel packages stay inside their budget
- **WHEN** a pull request changes one of those packages
- **THEN** the two counts its description states for it, working code and tests, are not above its numbers
