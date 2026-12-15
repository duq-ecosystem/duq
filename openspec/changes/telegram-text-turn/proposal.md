# Proposal

## Why

After `foundation` the processes exist and do nothing for the user. This change delivers the first thing the user
observes (`docs/capabilities.md`, order 1): the owner sends a text message to Duq in a private Telegram chat and gets
a text answer written by a model. It also introduces the engine interface (A-11) and its conformance suite (A-13,
A-14) with the first adapter, the Antigravity CLI.

## What Changes

- The core receives Telegram updates by long polling (`getUpdates`) and sends answers with the Bot API method
  `sendMessage`. Nothing on the server is opened to the internet. `docs/architecture.md` named a webhook; it is
  changed.
- Only the owner's private chat is served. Updates from anyone else and from other chat types are ignored. A message
  of the owner that is not text gets a fixed reply.
- Every accepted message becomes a row in the turn queue in Postgres (A-7). Turns of a chat run one at a time, in
  the order the messages arrived.
- The core asks one node, named in the configuration, to run each turn (A-8): a command over the bus, the outcome
  back as a durable JetStream event, progress (thought and text chunks) as plain bus messages that `live-answer`
  will later show.
- The conversation of a chat continues from message to message, also after a restart of the node or of the core.
- A turn that fails tells the owner so in the chat. A turn that is running when the core restarts keeps running and
  is answered after the start. A turn that is running when the node restarts is reported as failed.
- A message that arrives while the node is away waits in the queue and is answered when the node is back.
- The node gets the engine interface with streaming, the Antigravity CLI adapter behind it (Agent Client Protocol
  over `agy acp`), and the engine conformance suite, which runs every engine scenario against every registered
  adapter on a scripted double of its runtime.
- The node rejects every tool permission request of the runtime: the model cannot run commands or change files
  (A-12).
- The core gets database migrations (goose), run at start.
- `docs/architecture.md`, `AGENTS.md`, `README.md`, `.env.example`, and `compose.yaml` are aligned with the above.

What the owner observes after this change: writes "hello" to the bot in Telegram and gets an answer; writes a second
message that refers to the first and the answer shows the model remembers it.

## Capabilities

### New Capabilities

- `telegram-text-turn`: text in, text out, in the owner's private Telegram chat.

### Modified Capabilities

- `foundation`: the stack scenario runs with a Telegram double and an engine double and ends with an answered
  message.

## Stored

| Table | Owner module | Why it exists |
|---|---|---|
| `turns` | `internal/turns` | The turn queue of A-7 and the state of every turn: without it a message accepted from Telegram is lost on a restart and two turns of one chat could run at once |
| `sessions` | `internal/turns` | The engine session of each chat: without it the conversation starts from nothing after the node restarts |
| `goose_db_version` | goose | Which migrations are applied |

## Deliberately absent

Streaming of the answer and a "typing" status (`live-answer`); stopping or steering a running turn
(`stop-and-steer`); voice, images, files; group chats; formatting of the answer (it is sent as plain text); other
people than the owner; long-term memory across conversations; tools with consequences and approvals; a way to start
a new conversation; timeouts of our own; re-running a turn interrupted by a node restart; a second engine adapter; a system prompt of
our own.

## Impact

- New Go packages: `internal/telegram`, `internal/turns`, `internal/engine`, `internal/engine/agy`,
  `internal/migrations`.
- New dependencies: `pressly/goose/v3`, `mymmrac/telego`, `cenkalti/backoff/v5`, `coder/acp-go-sdk`.
- New bus messages in `duq.node.v1`; one JetStream stream.
- New configuration variables (design D-2); the node's machine needs the Antigravity CLI installed and signed in
  for root.
