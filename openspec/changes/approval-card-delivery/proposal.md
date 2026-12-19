# Proposal

## Why

Two defects of `owner-approval` in the Telegram adapter stop the core for good. A button pressed while the core was
down is acknowledged too late: Telegram refuses `answerCallbackQuery` with `400 Bad Request: query is too old and
response timeout expired or query ID is invalid`, `Receive` fails with the update unconfirmed, and every restart takes
the same update and fails the same way. A card whose text is longer than the 4096 characters `sendMessage` accepts is
refused by Telegram, so the turn that asked for the approval is never closed and its card is sent, and refused, at
every start.

## What Changes

- A press whose acknowledgement Telegram refuses as too old is taken as any other press: it reaches the core, its
  update is confirmed, and `Receive` goes on. Every other failure of the acknowledgement still fails `Receive`.
- A card longer than one Telegram message is sent as several messages, cut by the rule long answers are cut by, with
  the `Approve` and `Reject` buttons under the last one. The identifier the channel returns is the one of the message
  with the buttons, so the buttons are cleared as before.

## What is stored

Nothing new. No table and no event changes: `approval.shown` keeps the identifier of the message with the buttons.

## What is deliberately absent

- No shortening of the arguments on a card: the owner confirms the whole frozen call or none of it.
- No record of the parts of a card already sent: a card whose sending failed part-way is sent again whole at the next
  start, and the parts sent before stay in the chat without buttons.
- No limit on the size of a tool's arguments.
- No retry and no timer around the acknowledgement.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: a press acknowledged too late is still taken; a card longer than one message is sent in parts
  with the buttons under the last.

## Impact

- Code: `internal/channel/telegram/approval.go` and its tests. No other package, no dependency, no variable.
