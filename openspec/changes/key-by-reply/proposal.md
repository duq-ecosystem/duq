## Why

A server that needs a key stops its connection with `The owner sends: /key <name> <key>`. The project owner rejects
a command the owner has to type: the owner tells Duq in words, and Duq does the rest. The key still must not reach
the model or the journal, so it cannot simply be written into the conversation.

## What Changes

- When a connection needs a key, Duq itself asks the owner for it with a message of its own that the messenger
  shows as waiting for a reply. The owner answers that message with the key and nothing else.
- The answer goes past the model and the journal into the store of secrets, and the connection goes on.
- A server that needs several values asks for them one after another.
- The text the model receives says that the owner was asked; it names no command.
- **BREAKING** The command `/key` is removed: there is one way to give a key.

## What is stored

- The table `connectors` gains the column `asked`: the identifier of the message Duq asked the key with, null when
  nothing is asked. It is there because the answer may come after a restart, and the answer names only the message
  it replies to.

## What is deliberately absent

- The removal of the owner's message with the key from the chat: nobody asked for it.
- A key written into the conversation and taken by the model through a tool: it would be kept in the journal and
  sent to the model provider.
- A page of Duq's public address to type the key into: an installation may have no public address.
- A time after which a question stops waiting; a question is over when the connector is connected or removed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the requirements "A server's key goes past the model into the store of secrets" and "The
  same actions are commands of the core for debugging".
- `start-signal`: `key` is no longer a command of the core.
- `telegram-text-turn`: a new requirement, the question that waits for a reply.

## Impact

- `internal/channel` (the port `Questions`, `Inbound.Answer`), `internal/channel/telegram`.
- `internal/connectors` (`Manager`, the store, `connectorstest`, `postgres`), `internal/migrations`.
- `internal/agent` (an answer of the owner to a question), `cmd/duq`.
- `docs/architecture.md`, `AGENTS.md`, `README.md`.
- No new dependency, process or variable.
