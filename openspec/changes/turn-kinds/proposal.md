## Why

The owner asked to bring the project to full conformance with SOLID and clean architecture. An independent reading of
`internal/agent` and `internal/channel/telegram` found that what differs between the kinds of an input is decided in
four functions of the agent, so a new kind means editing each of them; that several steps are written twice; and that
a message with choice buttons is sent past the one function that cuts a long text.

## What Changes

- Everything that differs between the kinds of an input (what its arrival folds, the text of its turn, its start,
  what the owner has seen of it, what precedes its step) is one value per kind in one table. An input of a kind the
  table does not hold is the error it is today.
- The decision of an approval (clearing its card, then the event `approval.decided`) is one method, used when the
  owner presses and when a new message closes the approvals.
- The start of a turn that was not started is one method. A turn that ends without a step appends `turn.started` and
  `turn.finished` in one append.
- The origin of an inbound message, `<channel>:<message id>`, is built by one function.
- The Telegram adapter sends a message with choice buttons through the function that sends an answer and an approval
  card, so a text longer than one rich message is cut the same way. A draft line is made by the adapter's one
  function of a plain text.
- Nothing else the owner observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the kinds of an input are one table of the agent.

## Impact

Code: `internal/agent`, `internal/channel/telegram`, `AGENTS.md`. Stored: nothing new; the events of the journal keep
their types and data. Dependencies: none. Absent on purpose: a new kind of input, a change of the channel port
(`ResolveApproval` keeps its status, which the spec `owner-approval` names), a change of a text.
