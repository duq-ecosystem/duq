## Why

`core-survives` tells the model of an answer that could not be sent and of a card that could not be shown by a user
message in the context, and ends the engine session with each. The session is ended for a reason its design states
(D-5): "an adapter with a session gives its runtime only the latest message, so a notice in an older place would not
be read". The adapters do not do that. `internal/engine/transcript.Prompt`, the one function both adapters of a
vendor's runtime build their texts with, gives a kept session one text per message after the last assistant message
(`engine-claude`, "one text per message after the last assistant message"). A notice is appended after the
`model.replied` of its turn, so it stands after the last assistant message and is given to the kept session with the
owner's next message, as the notice of an approved or rejected call already is.

So one failed send to Telegram throws away a session in which nothing is wrong: the next call rebuilds the whole
conversation as a `<conversation_history>` block, and the provider's cache of the session is lost.

## What Changes

- A notice of an undelivered answer and of an unshown card is a user message of the context and nothing else: the
  engine session of the latest `model.replied` is kept.
- The words "in a new engine session" of the two requirements go, and their scenarios state the session the next
  call names.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: the session of the call that carries the notice of an undelivered answer.
- `owner-approval`: the session of the call that carries the notice of an unshown card.

## Requirements of open changes this change builds on

`core-survives`, unarchived on `master`, adds both requirements; they are modified here from their text in
`openspec/changes/core-survives/specs`. No other open change touches them. `core-survives` is archived first.

## Impact

Code: `internal/agent/events.go`, the method `tell` of the fold's state loses the line that ends the session. Tests
of the package: the two tests of the notices assert the session of the next call.

Stored: nothing new, no table, no event. The journal's events keep their form: the session is folded from
`model.replied`, `context.compacted` and `turn.finished` as before.

Dependencies: none added, none removed.

Deliberately absent:

- No change of a failed or interrupted turn: it still ends the session, since the runtime's session may hold its
  message unanswered.
- No change of `internal/engine/transcript` or of an adapter: they already give a kept session every message after
  the last assistant one.
