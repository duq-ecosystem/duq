## Why

The owner asked to bring the project to SOLID. The type `Agent` of `internal/agent` has six duties: it takes what
arrives from the channels, keeps the journal and its fold, runs the turns on the engine, leads the approvals on the
channel, greets a version, and tells the owner a text. It names the approval gate and the discovery of tools by
their concrete types, and it chooses what to do with a turn and with an event by `switch`.

## What Changes

- `internal/agent` is made of types with one duty each: the ledger (the journal and its fold), the intake (what
  arrives from a channel), the approvals (the cards and the approved call), the turns (the engine's steps, the
  compaction, the delivery), the greeter (the note of a version). `Agent` builds them, starts them and runs them.
- The agent names the gate by an interface it declares, and is given the wrapping of a turn's tools as a function;
  `cmd/duq` gives it the approval gate and the discovery.
- What precedes a turn's step is chosen by the kind of its input from a table; an event of a turn is folded by the
  handler of its type from a table.
- Nothing the owner observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the application is made of parts with one duty each and names the gate and the discovery by what
  they offer.

## Impact

Code: `internal/agent`, `cmd/duq/core.go`, `.golangci.yaml` (the import rules of `internal/discovery`), `AGENTS.md`.
Stored: nothing. Dependencies: none. Absent on purpose: new packages under `internal/agent`, any change of an event,
a text or a log line.
