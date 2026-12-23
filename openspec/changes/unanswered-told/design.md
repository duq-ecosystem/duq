## Context

`state.tell` puts a framed text of the core into the context as a user message of a turn (`internal/agent/events.go`).
The fold calls it for a failed send, a failed turn and a card that could not be shown. An approval a message left
unanswered was the one word of the core to the model that went another way: through `turn.unanswered` into
`messageSeen` (`internal/agent/context.go`).

## Decisions

- **D-1. One way.** The fold of `approval.decided` calls `state.tell` for `unanswered` with the line the requirement
  states. The text is the core's own (`said.Ours`): the tool's name and the arguments stand in it as they stand in
  the line of an `unshown` approval.
- **D-2. Where the message stands.** `approvals.closeUnanswered` appends the decisions to the turn of the owner's
  message before `ledger.start` appends its `turn.started`. The fold therefore puts each line into the context
  before the owner's message, in the order the approvals were requested, and all of them carry the seq of that
  turn: a compaction, which cuts the context at a turn, keeps or summarises them with the message.
- **D-3. No mechanism.** No event, field of an event, timer, limit or check is added; one field of the turn is
  deleted.

## Structure

`internal/agent` alone: `events.go` (the fold of `approval.decided`, the type `turn`) and `context.go`
(`messageSeen`). No port, package or library changes.

## Alternatives refused

- **Tell everything by lines in front of the message.** Refused: a failed send and a failed turn are told after the
  turn's answer, where no message of the owner stands.
