## Why

Who is answered is the application's decision: the intake checks the owner of every inbound message. A message
without text never reaches it: the Telegram adapter answers `Only text messages are supported.` itself, to anyone
who writes to the bot in a private chat, so a stranger is answered past the owner check, and a policy of the
conversation lives in an adapter.

## What Changes

- A channel hands a private message without text to the application as it hands any other, with an empty text.
- The intake answers it: a stranger gets the stranger's reply, the owner gets `Only text messages are supported.`.
  Nothing of it is stored, as now.
- **BREAKING (for a stranger only)**: a stranger who sends a photo reads the stranger's reply, not the fixed reply.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: a textless message is answered by the application, after the owner check.

## Impact

Code: `internal/channel/telegram/telegram.go`, `internal/agent/intake.go`, `internal/channel` (the comment of
`Inbound.Text`). Stored: nothing. Dependencies: none.
