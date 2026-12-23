## Why

A review named eight places where an error is swallowed. Read against the code and the requirements in force, one
of them drops an error with no trace, two were removed by earlier changes, and five do what a requirement states.

The one: `accept` of `internal/nodes/link/link.go`. The core calls `Accepted` on a tunnel it has just accepted, and
when the node fails that call the core closes the tunnel and keeps nothing of the error: `Link` has no log. The node
opens its tunnel again after each end, so a node that fails every acceptance, one that serves no `Accepted` or
whose readiness cannot be sent, connects and is dropped without end, and the core's log holds nothing of it. The
root is that the hook of the library (`OnReverseTunnelOpen`) returns nothing, and the link was given nowhere else to
put the error.

The others, as they are now:

| Place | What it does | Verdict |
|---|---|---|
| `cmd/duq/main.go`, `forOwner` | A command that fails after `SIGINT` or `SIGTERM` ends with `duq: interrupted` alone | The requirement of `owner-identity` and `signin-retry`: one line, the exit status 130 |
| `internal/engine/process`, `killGroup` | Tolerated `no such process` | Gone with `runtime-group-killed-unreaped` |
| `internal/engine/process/kept.go`, `Run` | Read a tool's failure out of a context's cause | Gone with `step-stop-one-rule` |
| `internal/engine/native/wire.go`, `do` | A body of a refusal that holds no message gives the text of the status | The requirement of `engine-native`: the status's text "and nothing more" |
| `internal/engine/claude/process.go`, `next` | The end of the output is `the Claude CLI exited without a result.` | A named outcome; the exit status is logged as `engine exited` (`engine-claude`) |
| `internal/engine/antigravity/runtime.go`, `cause` | An error of the connection after the exit is `the engine exited: <status>` | The requirement of `engine-isolation` |
| `internal/engine/mcpbridge/bridge.go`, `call` | The error of a tool whose step has ended is logged | The requirement of `engine-claude`; it is also the error of the call the runtime gets |
| `internal/nodes/link/link.go`, `accept` | The failure of `Accepted` is dropped | Fixed here |

## What Changes

- The link is built with the core's log, and the failure of a node to take its acceptance is logged as an error,
  `node not accepted`, with the node's name and the error, before its tunnel is closed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `node-link`: a new requirement, `A node that fails its acceptance is logged`, states what the core does
  with a node that fails `Accepted`.

## Impact

Code: `internal/nodes/link/link.go` and its test; the two calls of `link.New`, in `cmd/duq/core.go` and in the test
of `internal/node`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No retry of `Accepted`, no count of failures and no refusal of a node that failed before: the node opens its
  tunnel again by its own rule, and each failure is one record.
- No record for a tunnel that the core refuses for its name or key: the node is told so by the status
  `Unauthenticated`, and writes it itself.
