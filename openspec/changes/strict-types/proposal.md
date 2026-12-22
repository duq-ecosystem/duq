## Why

Three places of the working code take or keep a value as `any` where its type is known when the code is written, so
the compiler checks nothing of it: the field a configuration error is named by, the answer of the registry, and the
data of an event of a turn before it is written to the journal.

## What Changes

- `environment.Name` takes a function that returns a pointer to a field, of the field's own type, instead of `any`:
  a call that returns anything but the address of a value does not compile.
- The client of the registry reads an answer into the type its caller names, instead of into `any`.
- A type of event of a turn carries the type of its data: an event is written with the data of its type and read by
  a handler of the same type, and the compiler refuses any other.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: a value whose type is known is not passed as `any`.

## Impact

Code: `internal/environment`, the calls of `environment.Name` in `cmd/duq` and `cmd/duq-node`,
`internal/connectors/registry`, `internal/agent`.
Stored: nothing; the events of the journal keep their types and their data.
Dependencies: none.
Deliberately absent: a linter rule that forbids `any` (`forbidigo` cannot tell a value's type from the constraint of
a type parameter); `api.writeJSON` and the value types of `secrets.Name`, `nodes.Name` and `nodes.Key`, which the
change `ports-true` makes; `any` where it is the type itself — the constraint of a type parameter, a signature a
library dictates (gRPC, `grpctunnel`, ACP, `fmt`), and a JSON value of no known shape (`toolschema.Check`,
`journaltest`).
