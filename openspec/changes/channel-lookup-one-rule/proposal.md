## Why

"The channel adapter of a name" is looked up twice, and an unknown name is refused in two texts, as the engine
adapter of a name was before `engine-lookup-one-rule`.

- `registry.Get` (`internal/channel/registry`) answers `no channel adapter named "x"`. The core and `duq pair` read
  it and name `DUQ_DEFAULT_CHANNEL` before it.
- `install.channelInstall` (`internal/install`) looks the name up again in the map it is given, which is the
  registry's, and answers `unknown channel "x": one of telegram`.

A wrong `DUQ_DEFAULT_CHANNEL` is told with the names of the channels by the installer and without them by the core.

## The decision

One text for an unknown channel, in every program, the one that tells what to write instead:
`unknown channel "<name>": one of <the names, sorted>`. It is the decision of `engine-lookup-one-rule` for the same
rule of the other kind of adapter: one rule is one function, and one function answers in one text.

## What Changes

- The adapter of a name is one function, `adapter.Named` of `internal/channel/adapter`, the package both the registry
  and the installer import: it takes the adapters by name and the name, and refuses an unknown name with
  `unknown channel "<name>": one of <the names, sorted>`.
- `registry.Get` returns what `adapter.Named` returns for the registry's map. The text
  `no channel adapter named "<name>"` goes.
- `install.channelInstall` asks `adapter.Named` for the adapter and keeps its own refusal, of a channel that does not
  implement the pairing. Its own lookup goes.
- The core and `duq pair` end with `duq: DUQ_DEFAULT_CHANNEL: unknown channel "nothing": one of telegram`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `channel-choice`: the one lookup; what the registry's `Get` answers; the text of a `DUQ_DEFAULT_CHANNEL` that
  names no adapter.
- `telegram-text-turn`, `signin-terminal`, `owner-identity`: the text of an unknown default channel in their
  scenarios.

## Requirements of open changes this change builds on

None. No open change modifies `The registry of channel adapters`, `The configuration of channel-choice`, `The
configuration of telegram-text-turn`, `The core greets in the configured default channel` or `The configuration and
the libraries of owner-identity`. `engine-lookup-one-rule` deletes `engineAdapter` of the same file,
`internal/install/engine.go`; whichever is merged second also drops the imports the file no longer needs.

## Impact

Code: `internal/channel/adapter` (`Named`), `internal/channel/registry/registry.go` (`Get`),
`internal/install/engine.go` (`channelInstall`). Tests: the text in `cmd/duq/main_test.go`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No function shared with the engine adapters: `engine/adapter.Adapter` and `channel/adapter.Adapter` are two types
  of two packages that import nothing of each other, and one generic lookup would need a package of its own for
  seven lines, with the word of the kind as an argument.
- No change of `internal/channel/telegram`, of the port `channel`, or of what the installer's menu offers.
