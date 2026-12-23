## Context

`turns.advance` runs the first open turn; a finished one is given to `turns.deliver`. A turn is closed when its
answer is delivered, withheld or failed and every approval it requested is shown or closed as `unshown`
(`state.closeIfComplete`).

## Decisions

- **D-1. The order of `deliver`.** `approvals.show` first, then, for a turn not answered yet, `deliverAnswer`. Both
  conditions of `closeIfComplete` are as they were, so a turn is closed by whichever comes last; a turn of an older
  journal that is answered and owes a card is shown the card and closed.
- **D-2. The fold needs no change.** A card that cannot be shown is told to the model by `state.tell` when its
  `approval.decided` is folded; it stands after the turn's assistant message whether the answer was sent before or
  after it.
- **D-3. One rule of the outcome of a send.** `show` appends the outcome of the send, `approval.shown` or
  `approval.decided` of the status `unshown`, and logs after the append returned without an error. In a context the
  core's stop has ended the journal appends nothing, the append's error is returned, and nothing is logged:
  `deliverAnswer` and `sendFailed` do the same for a message of an answer.
- **D-4. No mechanism.** No event, field, timer, limit, key or check is added.

## Structure

`internal/agent` alone: `turns.go` (`deliver`), `approval.go` (`show`). No port, package or library changes.

## Alternatives refused

- **Record `approval.shown` before the send.** Refused: a stop between the record and the send would lose the card
  for good, and the approval could never be answered.
- **Send the card during the step, when the call is gated.** Refused: the step's events are appended when the step
  ends, and a card of an approval the journal does not hold could be pressed.
