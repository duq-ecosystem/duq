## Context

`state.tell` (`internal/agent/events.go`) is called by the fold of `answer.undelivered` and of an `approval.decided`
of the status `unshown`. It appends the notice to the context under its turn and sets `state.session` to empty.

Where a notice stands: `turns.step` appends `model.replied` and `turn.finished` together; `turns.deliver` then sends
the answer and shows the cards, and appends `answer.undelivered` or `approval.decided`. Turns run one at a time, so
no later turn has put a message into the context yet. The notice is therefore the first message after the assistant
message of its turn.

What a kept session is given: `transcript.Prompt(req, fresh)` walks back from the end of `req.Messages` to the last
assistant message and returns one text for every message after it. `internal/engine/claude` and
`internal/engine/antigravity` call it and nothing else. The notice of an approved or rejected call
(`turn.approvalNotice`) reaches a kept session by this same rule and has never ended it.

The origin of the reset is the sentence of D-5 of `core-survives`, which describes an adapter that reads the latest
message only. No such adapter exists.

## Structure

No package, port, table, event, variable or library is added or removed. One file of working code changes:

| Name | What changes | Decision |
|---|---|---|
| `state.tell`, `internal/agent/events.go` | Appends the notice; no longer writes `state.session` | D-1 |

`internal/agent` depends on nothing new. `internal/engine/transcript` and the adapters are unchanged.

## Decisions

- **D-1 A notice is a message of the context and nothing else.** `tell` appends the user message under its turn.
  The session stays the one of the latest `model.replied`, and the next call's request names it; the adapter gives
  the session the notice and the owner's message, the two messages after the last assistant one.

  *Rejected:* keeping the reset "to be safe": it is a mechanism with no cause, and it costs the session's cache and
  a rebuilt history on every failed send. *Rejected:* a check in `tell` that the notice stands after the last
  assistant message: the order of the appends guarantees it, and a guard would say otherwise.

## Risks

- An engine adapter written later that gives a kept session the latest message only would lose a notice. The port
  already forbids it: `engine-claude` states "one text per message after the last assistant message", and the notice
  of an approval decision depends on the same rule.
