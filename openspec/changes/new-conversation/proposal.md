# Proposal

## Why

`telegram-text-turn` keeps all turns of a chat in one engine session, forever. The owner has no way to end a
conversation: an old subject stays in front of the model for every later message, and the only event that starts a
new session is the loss of the old one. This change gives the owner that control (`docs/capabilities.md`, order 2).

## What Changes

- A message of the owner whose text is exactly `/new` starts a new conversation: the core forgets the engine session
  of the chat and answers `New conversation started.`. The next message runs in a new session.
- `/new` takes its place in the chat's queue like any message: messages sent before it are answered in the old
  conversation, messages sent after it in the new one.
- `/new` is handled by the core alone; it works while the node is away.
- The bot's command menu in Telegram lists `/new`.

## What is stored

No new table and no new column. `/new` is a row of `turns` like any accepted message; handling it deletes the chat's
row of `sessions` and stores the fixed answer in the turn, in one transaction.

## Deliberately absent

- No compaction or trimming of our own. The context of a session belongs to the engine (A-11); the Antigravity
  runtime compacts its own context when it fills. The owner's control is `/new`.
- No automatic new conversation by time of day or by silence.
- The old session's files stay on the node. Removing what Duq knows is the `forgetting` capability.
- No other commands. Any other text that starts with `/` is an ordinary message for the model, as before.
- The turns of the old conversation stay in `turns`.

## Impact

`internal/turns` (dispatch), `internal/telegram` (command registration in the polling loop), the Telegram double
(`setMyCommands`), tests in `test/e2e`, `docs/capabilities.md`.
