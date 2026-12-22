## Why

Six places of the working code hold a branch nothing reaches, or one fact written more than once. Each is read, and
kept, as if it did something.

- `command.Call.Reply` returns an error, and every command checks it; the one implementation, `intake.reply`, has
  returned nil always since `core-survives` (a reply that cannot be sent is logged). The branch lives only in a
  test double, and one scenario of `engine-command` still requires it.
- `link.client` asks `tunnel.Ready()` and the context before a call, and `answered` maps the status `Unavailable`
  and the context's end after it: two roads to `nodes.ErrNotConnected` and to the context's error. The library
  answers a call of a name with no tunnel with `Unavailable` by itself, and the check before the call can go stale
  between itself and the call.
- `takeCallback` ignores a press whose sender has the identifier 0; the Bot API always gives a callback query its
  sender.
- The text `node disconnected` is written in the adapter of the link and in the nodes in memory.
- `draftOf` tests that the text `shown` returned is not white space; `shown` returns no such text as sent.
- The comment of `turns.advance` says an answer that could not be sent is an error; since `core-survives` it is not.

## What Changes

- `command.Call.Reply` returns nothing; the commands and `intake.reply` lose the error.
- `link.client` is the client of the tunnel; `answered` alone names what a failed call is.
- The check of a press's sender goes.
- `nodes.ErrDisconnected` is the one place of the error of a node that went away.
- The second test of an empty draft goes; the comment is corrected.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-command`: the port's reply returns nothing; the scenario of a failing reply goes.

## Impact

Code: `internal/command/command.go`, `internal/command/enginecommand`, `internal/command/commandtest`,
`internal/connectors/manager/command.go`, `internal/agent/{command,intake,live,turns}.go`, `internal/nodes/nodes.go`,
`internal/nodes/link/link.go`, `internal/nodes/nodestest/memory.go`, `internal/channel/telegram/receive.go`.

Stored: nothing. Dependencies: none.

Deliberately absent: `InfoResponse.name`, which the core no longer reads, stays in `proto/`: a node of an earlier
version is asked by a core of a later one, and retiring a field is a change of the wire, with its own rules of
`buf breaking`.
