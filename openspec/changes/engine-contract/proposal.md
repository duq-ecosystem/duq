## Why

The owner asked to bring the project to full conformance with SOLID and clean architecture. An independent reading of
`internal/engine` found that the three adapters of the engine port do not keep one contract (the parts of a reply come
in two orders; the engine reached over gRPC loses two of the port's errors), that the port package holds logic of the
adapters, that one adapter reads the machine's environment past its configuration, and that the same steps are
written twice in the two adapters of a vendor's CLI.

## What Changes

- The reply of every engine has its parts in one order, stated in the port: the reasoning, the tool parts of the
  step, the text. The native adapter, which put the tool parts first, follows it.
- The engine reached over gRPC returns every error the port names: `ErrToolRejected` and `ErrClosed` too.
- What the adapters share and is not an interface or a value (the start of a runtime, a step bounded by its timeout)
  leaves the port package for `internal/engine/process`. A started runtime is one value, `process.Process`, that both
  CLI adapters use to kill it, wait for it and ask whether it runs. A private file is written by `atomicfile.Write`.
- The Claude adapter takes `PATH` from its configuration, which the composition root fills from the program's
  environment.
- The bridge gives the value of the `Authorization` header a runtime presents; no adapter builds it.
- One function of the port gives the block of a conversation's summary; one function of `internal/tools` gives the
  arguments of a call that names none.
- A tool call that reaches the client of the engine port when no tool was offered ends the call with an error. A
  response of the model provider whose body cannot be read says so in its error.
- Nothing the owner observes on the engines of a vendor's CLI changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: every engine keeps one contract of a reply and of its errors; the engine port holds no logic of its
  adapters.

## Impact

Code: `internal/engine` and every package under it, `internal/tools` (one function), `cmd/duq` (the field `Path` of
the engine's configuration), `proto/duq/engine/v1` (two values of `FailureKind`, added, none retired) and
`internal/gen`, `.golangci.yaml` (the import rules of the new package), `AGENTS.md`, `docs/architecture.md` (A-2, A-3).
Stored: nothing new. A journal written by the native engine from now on holds the tool parts of a step between the
reasoning and the text; a turn is folded by the types of its parts, so older events read as before. Dependencies:
none. Absent on purpose: a change of a prompt, of a text for the owner, of a timeout or of a runtime's arguments.
