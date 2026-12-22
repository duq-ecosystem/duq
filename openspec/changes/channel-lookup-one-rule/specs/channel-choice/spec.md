## ADDED Requirements

### Requirement: The channel adapter of a name is looked up by one function

The adapter of a name SHALL be looked up by one function, `Named` of `internal/channel/adapter`, which `Get` of the
registry calls with the registry's map and the installer with the channels it is given. It SHALL refuse an unknown
name with `unknown channel "<name>": one of <the names, sorted>`.

#### Scenario: Pipeline: The lookup of an unknown channel names the channels there are

- **GIVEN** the adapters named `chat` and `voice`
- **WHEN** the adapter named `fax` is looked up among them
- **THEN** the error is `unknown channel "fax": one of chat, voice`

## MODIFIED Requirements

### Requirement: The registry of channel adapters
`internal/channel/registry` SHALL offer `Adapters`, the adapters by name, the one place an adapter is added, by one
line; and `Get`, the adapter of a name, which answers by `Named` of `internal/channel/adapter`. It holds nothing
else.

#### Scenario: Pipeline: The installer is given the adapters as values
- **GIVEN** the installer's options with two channel adapters given by the test, one without `Install`
- **WHEN** the installer needs the default channel
- **THEN** it offers the one that declares `Install`, and imports no registry

### Requirement: The configuration of channel-choice
`DUQ_DEFAULT_CHANNEL` SHALL be the name of a registered channel adapter, a string without a default in code. The
core and `duq pair` refuse a missing or empty one with an error that names it, and a name of no adapter with
`DUQ_DEFAULT_CHANNEL: unknown channel "<name>": one of <the names, sorted>`, the error of the one lookup. The
variable an adapter's `Credential.Variable` names is read from the installer's environment only and is never written
to `.env`.

#### Scenario: Pipeline: A core without DUQ_DEFAULT_CHANNEL names the variable
- **WHEN** the core starts without `DUQ_DEFAULT_CHANNEL`
- **THEN** it exits with 1 and one line that names `DUQ_DEFAULT_CHANNEL`
