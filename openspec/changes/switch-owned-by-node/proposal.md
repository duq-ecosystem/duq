## Why

The switch of the engine is executed as a request of the side it stops, and the command that asks for it decides by
the core's copy of `.env`. Three findings of the audit of 2026-12-22 have this one origin:

- **F6.** `/engine <name>` of the engine the core was started with is answered `Engine: <name>` from the core's
  memory, and the node is asked nothing. `duq switch` writes `.env` and then starts the stack: when the start fails,
  `.env` names the new engine and the living core the old one. The owner cannot return from the chat, because the
  one name that would rewrite `.env` is the name the command answers by itself, and the next start of the stack
  changes the engine at a moment nobody chose.
- **F181.** The node runs `duq switch` in the context of the core's request. The switch recreates the core, the
  tunnel ends, the library ends the context of the request's handler, and the program is killed. The switch ends
  well only because Docker Compose, its child, is not killed with it. After the kill nobody reads how the switch
  ended.
- **F52.** The node's service is built in two steps: `NewService` leaves its stop empty and `Run` sets it later, so
  a service that is not yet run calls nothing when its readiness fails.

`AGENTS.md`: fix the place where the defect originates; keep one fact in one place.

## What Changes

- **The command asks the node for every name.** `/engine <name>` and a press send
  `Switching the engine to <name>.` and ask the node, the engine the core runs on included. The branch that answered
  by the core's copy is removed.
- **BREAKING** (what the owner observes): `/engine <the engine Duq runs on>` is answered
  `Switching the engine to <name>.` and then as `/engine` is, `Engine: <name>` with the buttons of the others;
  before, `Engine: <name>` alone. With no node connected it is answered
  `Engine not switched: node not connected`; before, `Engine: <name>`.
- **The node owns the switch.** The node runs the switch in the context of its own `Run`: the end of the request,
  of the tunnel or of the core does not end it, and the node's stop does. The handler waits for the switch and
  answers, as before, so a refusal reaches the chat while the tunnel lives.
- **The node says how the switch ended.** It logs `engine switched` or `engine not switched` with the request's
  identifier, the engine and the error.
- **BREAKING** (inside the module): `node.Run` takes `node.Node`, what a node is built from, and builds the service
  with its context and its stop. `node.NewService` and the exported `node.Service` are removed.
- Removed: the answer of `/engine <current>` without the node; the request's context as the lifetime of
  `duq switch`; the stop of the service set after its construction.

`duq switch` is not changed: it rewrites `.env` only when `.env` names another engine and then starts the stack
(`install`, `A switch run again starts the stack`), which is what returns an installation whose start failed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-command`: the node is asked for every name; what the owner is told when the node switched and the core
  still runs.
- `node-link`: the lifetime of a switch on the node; what the node logs of it; what `node.Run` is given.

## Requirements of open changes this change builds on

- `commands-apart` adds `A switch is asked of the node` to `engine-command`; this change modifies it.
- `node-ports` adds `The node's application is given two functions of the machine` to `node-link`; this change
  modifies it.

This change is archived after both.

## Impact

Code: `internal/command/enginecommand/enginecommand.go` (`switchEngine`), `internal/node/node.go` (`Node`, `Run`, the
service), `cmd/duq-node/node.go` (the one call of `node.Run`). `cmd/duq`, `internal/nodes`, `internal/nodes/link`,
`internal/node/host`, `internal/install` and `proto/` are not changed: no message changes.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No rollback of `.env` after a start that failed, and no second writer of `.env`.
- No reading of `.env` by the core, and no call that asks the node which engine the installation is on.
- No message to the owner about a switch whose start failed after the core was stopped: the core that would send it
  is gone. The node's log holds it, and telling the owner is a mechanism nobody named.
- No goroutine, queue or lock of switches on the node: two switches asked at once run as they did.
- No timeout of a switch.
