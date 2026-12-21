## Why

The journal's events are the application's own records, yet two of them are made of other packages' values: the
event of a requested approval embeds `approval.Pending` with that package's JSON tags, and the event of a decided
approval stores `channel.ApprovalStatus`, a value of the channel port. A change of the gate or of the channel port
would change what is stored.

## What Changes

- Every event of `internal/agent` is a struct of that package with its own fields and tags; it is filled from and
  turned into the values of the gate and the channel by a mapping in `events.go`.
- The stored JSON of every event is byte for byte what it is today.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the stored form of an event is declared where it is stored.

## Impact

Code: `internal/agent`. Stored: nothing changes. Dependencies: none. Absent on purpose: record structs for
`dialog.Message` — by `A-19` the conversation's values are in the OpenTelemetry form, and that form is what the
journal keeps; `connectors.ClientDocument`, which is the document Duq serves, by its definition.
