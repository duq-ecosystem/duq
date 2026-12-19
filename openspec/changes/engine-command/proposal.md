# Proposal

## Why

`duq switch <engine>` switches the engine of an installation in seconds, but only from a terminal on the server. The
owner talks to Duq in a chat and wants to switch there: see the engine Duq runs on, press the one to switch to, and be
told when Duq is on it.

## What Changes

- `/engine` becomes a command of the core, in every channel: it is answered by the core itself and never reaches the
  model or the journal. Without a name it shows the engine Duq runs on and, in a channel with buttons, a button for
  every other engine; `/engine <name>` and a press on a button switch.
- A switch is `duq switch <engine>` of `engine-switch`, run on the server by the node at the core's request: the core
  asks the node over the link, the node runs the program of its install directory. The core says that it switches,
  and, once it runs on the engine, that it does.
- The channel port gains messages with choice buttons, an optional interface the Telegram adapter implements.
- The core is given the name of the server's node, `DUQ_NODE_NAME`, which `.env` already holds.

## What is stored

Nothing. The engine stays in `DUQ_ENGINE` of `.env`, written by `duq switch`. The command and the press are not kept
in the journal: the platform delivers an unconfirmed one again, and the command changes nothing when Duq already runs
on the engine.

## What is deliberately absent

- No check of which engines are signed in or installed: the menu shows every engine adapter. A switch to an engine
  whose runtime is not installed is refused by `duq switch` with its cause; a signed-out engine says so in its first
  answer.
- No word to the owner when the stack does not start on the new engine: the core is down then, and `duq switch` on
  the server is the way back.
- No removal of the buttons after a press, and no state of a menu.
- No switch for anybody but the owner.
- No other request of the node than the switch of the engine.

## Capabilities

### New Capabilities

- `engine-command`: the owner sees and switches the engine from the chat.

### Modified Capabilities

- `start-signal`: every command of the owner reaches the model, except the commands of the core.
- `node-link`: the node switches the engine at the core's request.

## Impact

- Code: `proto/duq/node/v1/link.proto` and `internal/gen`, `internal/nodes`, `internal/nodes/nodestest`,
  `internal/nodes/link`, `cmd/duq-node`, `internal/channel`, `internal/channel/telegram`, `internal/agent`, `cmd/duq`,
  `deploy/compose.yaml`, `AGENTS.md`, `docs/capabilities.md`. No dependency, no migration, no new variable in `.env`.
