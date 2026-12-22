## Why

Three programs of `cmd/duq` build the engine: the core (`readCoreEngine`), `duq engine` (`serveEngine`) and
`duq login` (`configuredEngine`). Each wrote the same sequence for itself: read `DUQ_ENGINE` in a struct of its own
(`config`, `serveConfig`, `NamedRuntimeConfig`), find the adapter, read the seconds of a step, hand them to
`engineConfig`, which read the rest of the configuration by itself. The configuration of one engine was read in two
places, by the caller and by `engineConfig`, and the name of the engine in three structs.

Beside it, `core.go` carried the two addresses the core listens at from `serve` to `listen` through a struct made
for that one call, `addresses`.

## What Changes

A refactoring: no program reads another variable, requires another variable or prints another text for a wrong one.

- Which engine the environment names is one function, `readEngine`: it reads `DUQ_ENGINE` and returns the name with
  its adapter, `namedEngine`. An unknown name is refused there, with `DUQ_ENGINE` named, as `engineAdapter` did.
- What an engine is configured with in the program that runs its adapter is one function, `engineConfig`: it reads
  all of it, the seconds of a step included, in the struct of the adapter's kind (`ProviderPlace`, `RuntimePlace`).
- The three callers call both and add what is their own: the core, the client of the engine port for an adapter with
  a runtime and the store's sign-in otherwise; `duq engine`, its refusal of an adapter without a runtime and its
  listener; `duq login`, the place of the sign-in.
- `engineAdapter`, `NamedRuntimeConfig`, `serveConfig`, `addresses` and the field `EngineName` of the core's `config`
  go. `RuntimeConfig` becomes `StepLimit`, embedded in the two structs of a place.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes: the variables each program reads stay as `foundation`, `engine-isolation`,
`signin-terminal` and `architecture` state them.

## Impact

Code: `cmd/duq/core.go`, `cmd/duq/engine.go`, `configuredEngine` of `cmd/duq/login.go`; one call in
`cmd/duq/engine_test.go` follows the signature of `engineConfig`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No single function that returns the name, the adapter and the configuration at once. The core reads no
  configuration of an adapter with a runtime (`DUQ_ENGINE_ADDR` alone), and `duq engine` refuses an adapter without
  a runtime before a variable of its provider is asked for: both decide between the adapter and its configuration.
- No change of `notesSince`: it turns the notes of `internal/version` into the agent's, and `internal/agent` may not
  import `internal/version` (`A-3`).
- No change of `database.connectors` and `database.connectorTools`: they are two ports, `connectors.Store` and
  `connectors.ToolStore`, that `manager.Dependencies` takes apart, and nothing is forwarded.
- No change of `credentials` and `runtimeError`.
