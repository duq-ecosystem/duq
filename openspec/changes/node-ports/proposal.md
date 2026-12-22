## Why

The node's application declares two ports, `Installation` and `Readiness`, each an interface of one method with one
implementation (`internal/node/host`) and one caller. A port earns its interface when it has a double or a second
adapter; these have neither beyond a function of the test. A function says the same with less.

## What Changes

- **BREAKING** (inside the module) `node.NewService` takes the switch of the engine and the readiness as two
  functions; the interfaces `node.Installation` and `node.Readiness` are gone.
- `cmd/duq-node` gives `host.Installation{}.Switch` and `host.Readiness(socket).Ready`; `internal/node/host` is
  unchanged.
- The tests of `internal/node` give their functions directly; the type that adapted a function to `Installation`
  is gone.

No behaviour a user observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `node-link`: the node's application is given two functions of the machine in place of two ports.

## Impact

Code: `internal/node/node.go`, `internal/node/node_test.go`, `cmd/duq-node/node.go`.
Stored: nothing. Dependencies: none.

The delta is written against `node-link` as the change `ports-true` leaves it: this change is archived after
`ports-true`.

Deliberately absent: `host.Installation` as a plain function. The requirement `The package internal/node/host is
the node's side of the machine` names the type, and three lines do not pay for its change.
