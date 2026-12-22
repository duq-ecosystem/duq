## Why

"The engine adapter of a name" is looked up twice, and an unknown name is refused in two texts.

- `registry.Get` (`internal/engine/registry`) answers `no engine adapter named "x"`. The core, `duq login` and
  `duq engine` read it through `engineAdapter` of `cmd/duq`, which names `DUQ_ENGINE` before it.
- `install.engineAdapter` (`internal/install`) looks the name up again in the map it is given, which is
  `registry.Adapters()`, and answers `unknown engine "x": one of antigravity, claude, native`. The installer, the
  switch and the deployment read it.

The same mistake, a wrong value of `DUQ_ENGINE`, is told to the owner with the names of the engines by `duq install`
and `duq switch`, and without them by the core and `duq login`, where the owner then has to find the names elsewhere.
`ports-true` named the duplicate and left it "for a change after those are archived", because the two texts are
pinned by scenarios.

## Open question for the project owner

**One text for an unknown engine, in every program, or the two texts as they are?**

This change is written with the first answer, by recommendation: the one text is the installer's,
`unknown engine "<name>": one of <the names, sorted>`, since it is the one that tells what to write instead. The
core then ends with `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`.

With the second answer the duplicate stays as it is, since one lookup cannot answer in two texts, and this change is
closed.

No code is written before the answer.

## What Changes

- The adapter of a name is one function, `adapter.Named` of `internal/engine/adapter`, the package both the registry
  and the installer import: it takes the adapters by name and the name, and refuses an unknown name with
  `unknown engine "<name>": one of <the names, sorted>`.
- `registry.Get` returns what `adapter.Named` returns for the registry's map. The text
  `no engine adapter named "<name>"` goes.
- `install.engineAdapter` is deleted; `Install`, `Switch` and `Unattended` call `adapter.Named` with the engines they
  are given.
- `engineAdapter` of `cmd/duq/core.go` is not changed: it names `DUQ_ENGINE` before the error, as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: the registry's `Get` answers by the one lookup; what the core prints for an unknown engine.
- `signin-terminal`: what `duq login` prints for an unknown engine.
- `install`: what `duq login --status` prints for an unknown engine.

## Requirements of open changes this change builds on

None. No open change modifies `The package internal/engine/registry lists the adapters`, `The configuration of
signin-terminal` or `Login status tells an error from a signed-out runtime`, and none adds a scenario with either
text.

## Impact

Code: `internal/engine/adapter` (`Named`), `internal/engine/registry/registry.go` (`Get`),
`internal/install/engine.go` (`engineAdapter` deleted), `internal/install/install.go`, `switch.go`, `deploy.go` (one
call each). Tests: the two texts in `cmd/duq/main_test.go`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No change of the channel adapters: `registry.Get` of `internal/channel/registry` (`no channel adapter named "x"`)
  and `install.channelInstall` (`unknown channel "x": one of …`) are the same duplicate, and `channel-process`
  rewrites how a channel is found; it is not touched here.
- No change of what `/engine <name>` answers in the chat: the node's switch already answers `unknown engine "gpt"`
  (`engine-command`).
- No variable, no list of the engines kept anywhere but the registry's map.
