## Why

After a turn that failed, the model's next answer said its last reply "failed to send and never reached you". Seen
twice on production, after `Turn failed: the engine is signed out…` and after the time limit. The context holds a
failed turn as a message of the assistant with the text `Turn failed: <error>` (`A failed turn stays in the context
as it was answered`): the model reads, as words of its own, a text it never wrote, with nothing that says who wrote
it, whether the owner received it, or that no answer was given. An answer that could not be sent is another case
with a text of its own, `[undelivered answer: …]`, a user message of the core; the model took the first for the
second.

## What Changes

- The context holds a failed turn as the core's note, a user message as every word of the core to the model is:
  `[the turn of the message above failed before it produced an answer: <error>. The owner was sent "Turn failed:
  <error>" instead of an answer; no answer is owed for that message]`. It holds no `Turn failed: <error>` as a
  message of the assistant.

Unchanged: the owner is sent `Turn failed: <error>`; a failed turn ends the engine session; the note of an answer
that could not be sent.

## Capabilities

### Modified Capabilities

- `telegram-text-turn`: what the model is given of a failed turn.

## Impact

Code: `internal/agent/events.go` (`state.finish`). Stored: nothing new; the note is folded from `turn.finished`, as
the assistant's message was. Dependencies: none.

Deliberately absent: no new event, no change of what the owner is sent, no line of the system prompt.
