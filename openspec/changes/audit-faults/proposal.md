## Why

An audit of `master` found four places where the code does not hold what the specs promise.

- **A repeated switch says it switched when it did not.** `duq switch` writes the engine into `.env` and then starts
  the stack. When the stack does not start, `.env` already names the new engine, so the same command run again finds
  nothing to change, starts nothing, prints `Engine: <name>` and exits with 0. The owner is told in the chat
  `Engine not switched: the stack was not started again.` at every further attempt, and only the install command
  helps.
- **A connector removed while it is used is a failure of the core.** The owner's commands and the model's tools run at
  the same time, and an action reads the connector, asks its server and then writes. A removal in between makes the
  store answer that there is no such connector, which the manager returns as the core's error: a turn fails, and a
  command of the owner stops the core, against the decision of `core-survives` that the core does not fall from the
  failure of handling one message.
- **A renewal waits past the end of its request.** The one place a renewal takes is waited for without the request's
  context: while the token endpoint of one server hangs, a call of another server outlives its own time bound.
- **The service `engine` may run two steps at once.** The port says the caller never runs two steps at once. The core
  keeps to it, but a step the core cancelled returns to the core before the service has stopped its runtime, so the
  next step may begin beside the end of the last one, on one runtime and one bridge that hold no lock.

## What Changes

- `duq switch` to the engine `.env` already names leaves `.env` as it is and starts the stack.
- An action on a connector that is removed meanwhile answers `No MCP server is connected as <name>.`, as for a name
  that is not kept; a list of the connectors or of their tools leaves the removed one out; a removal of a connector
  that is gone meanwhile has done its work. A sign-in that is gone when a call renews it is the call's failure, not
  the core's.
- The wait for the place of a renewal ends with the request's context.
- The service `engine` runs one step at a time: a step that comes while another ends waits for its end.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: a switch to the engine of the installation starts the stack.
- `external-connectors`: a connector removed while it is used.
- `connector-sign-in`: the wait for a renewal ends with its request.
- `engine-isolation`: the service `engine` runs one step at a time.

## Impact

Code: `internal/install/switch.go`; `internal/connectors/manager` (`manager.go`, `provider.go`, `vault.go`);
`internal/engine/remote/server.go`. Stored: nothing. Configuration: none. Dependencies: none.

Deliberately absent:

- `.env` is not put back when the stack does not start: it names the engine the owner asked for, and the switch run
  again goes on from there.
- `/engine <name>` of the engine the core runs on still asks the node nothing (`engine-command`).
- No lock over a connector: an action does not hold up a removal while it waits for a server.
- No new time bound: a step that waits in the service `engine` is bounded by the context of its call.
