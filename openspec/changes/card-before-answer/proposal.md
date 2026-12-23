## Why

When the model asks for an action that needs the owner's confirmation, it calls the tool and then writes its words,
often about the card: "I have sent you a card". The core delivered the words first and the card after them, so the
owner read of a card that was not there yet. The order the owner reads was not the order of the facts: the call
came before the words.

The same place held a second difference from the one rule of a sent message. `turns.deliverAnswer` reads the outcome
of a send, records it, and logs it once the journal holds it; a send the core's stop cut short leaves nothing, and
only the message on its way when the core stopped may arrive twice. `approvals.show` followed that rule for the
journal, but logged the error `approval card not shown` before the journal held anything, so a stop while a card was
on its way logged a card that could not be shown, though nothing was recorded and the next start sends it.

## What Changes

- `turns.deliver` shows the cards of a finished turn, then sends its answer. The journal of such a turn ends with
  `approval.shown` and then `answer.delivered` or `answer.withheld`.
- `approvals.show` logs the outcome of the send of a card once the journal holds it, as the send of an answer's
  message is logged. A card on its way when the core stopped leaves nothing in the journal or the log and is sent
  by the next start; it alone may arrive twice.
- The requirement of the card says that rule in the words of the requirement of a long answer.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-approval`: `A gated call is shown as a card in the default channel` — the card is sent before the turn's
  answer, and only the card on its way when the core stopped may arrive twice.
- `engine-isolation`: `No text is decided once` — the order of `approval.shown` and `answer.withheld` in its
  scenarios.

## Impact

- Code: `internal/agent/turns.go`, `internal/agent/approval.go`.
- Stored: the same events of the table `events`; within a turn that asked for an approval, `approval.shown`, or
  `approval.decided` of the status `unshown`, now precedes the turn's `answer.delivered`, `answer.withheld` or
  `send.failed`. A turn of an older journal, answered and with a card not shown, is shown its card as before.
  No dependency, process, table or mechanism is added.

## Deliberately absent

- No record before the send of a card, and no key that would let the platform refuse a repeat: a card is one sent
  message, and the rule of a sent message is one. The card on its way at a stop may arrive twice; the press on
  either copy answers the same approval, and the second press finds it decided.
- A card that cannot be shown does not hold the answer back: its approval is closed as `unshown`, and the answer
  is sent.
- The draft of the answer, shown while the model writes, is not moved: it is not a sent message.
