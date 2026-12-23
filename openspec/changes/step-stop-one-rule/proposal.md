## Why

A step of the engine that its caller stopped ends with the error of the caller's context, and the agent tells a stop
from a failure by that error, by what it is (`Agent.Run`). The engine port did not say so: `Engine.Step` promised a
message or an error, and nothing about a stop. Each place that could end a step therefore decided for itself, from
the context:

- `step.Timed` (`internal/engine/step/step.go`), the bound of a step of every adapter;
- the two halves of the remote client, `sendRequest` and `receiveRun` (`internal/engine/remote/client.go`), each
  with its own `ctx.Err() != nil`, and only for an error of the stream: a tool that failed once the caller had
  stopped returned the tool's error, not the stop;
- `Kept.Run` (`internal/engine/process/kept.go`), which asked the context whether the failure it read from another
  context was a tool's or the end of the step: the provider's error travelled as the cause of a context and was
  taken back out of it by a comparison with the step's context.

The root is one: the rule of a stopped step had no owner, so every place that returns a step's error wrote it again.

## What Changes

A refactoring: nothing the owner observes changes, and no requirement changes.

- The port states the rule and holds it: `engine.Stopped(ctx, failed)` returns the error of `ctx` when `ctx` has
  ended and `failed` otherwise, and `Engine.Step` says that a step that fails once its context has ended returns the
  error of the context.
- `step.Timed` and `remote.Client.Step` apply it, each once. The client applies it to every failure of the step, as
  `Timed` does: `sendRequest` and `receiveRun` no longer read the context.
- The failure of a tool in the core is kept by the one that learns of it. `mcpbridge.Bridge` keeps the provider's
  error with the step and returns it from `Taken`; `Offer` takes what stops the step, not what fails it. `Kept.Run`
  reads the failure from `Taken` and reads no context.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. The requirements in force already state the rule for the adapters (`engine-claude`, the scenario `Pipeline: A
step that fails after its context ended returns the context's error`) and for the service (`engine-isolation`, the
scenario `Pipeline: A cancelled step is cancelled in the served engine`); both hold before and after.

## Impact

Code: `internal/engine/engine.go`, `internal/engine/step/step.go`, `internal/engine/remote/client.go`,
`internal/engine/mcpbridge/bridge.go`, `internal/engine/process/kept.go`, their tests, and the row of
`internal/engine` in `AGENTS.md`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No change of `forOwner` (`cmd/duq/main.go`). It ends a command of the terminal, not a step, and its rule is a
  requirement in force: a command that fails after `SIGINT` or `SIGTERM` arrived ends with `duq: interrupted`
  (`owner-identity`, `signin-retry`). It is the one owner of that rule.
- No change of `answered` (`internal/nodes/link/link.go`): the same rule of another port, `nodes`, whose contract
  suite states it.
- No contract suite of the engine port: the rule is one function, tested where it is, and applied in two places.
