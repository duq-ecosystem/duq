# owner-approval Specification

## Purpose

Every tool call from every engine passes through one dedicated safety gate behind interfaces: tools without consequences
run freely, while tools marked as having consequences wait for the owner's explicit confirmation in the chat, execute
with the exact approved arguments once, never expire while the chat is quiet, and clear cleanly as unanswered if the
owner moves the conversation on without pressing a button.

## Requirements

### Requirement: Every tool call passes through the approval gate
Every tool call from any engine SHALL pass through one dedicated approval gate behind `tools.Provider`, and import rules
(`A-3`) SHALL forbid calling a tool adapter outside `cmd/duq` and that gate. Tools with `Consequences` false SHALL run
at once. Tools with `Consequences` true SHALL NEVER invoke the provider on the model's call: the gate SHALL record a
frozen pending request and return a result stating that confirmation was requested in the chat.

#### Scenario: Pipeline: A tool without consequences runs freely through the gate
- **GIVEN** a gate wrapping a tool provider that offers `read_note` (`Consequences` false)
- **WHEN** `Call` is invoked on the gate for `read_note` with `{"path":"daily.md"}`
- **THEN** the underlying provider's `Call` is invoked once with `read_note` and `{"path":"daily.md"}`, its result is
  returned, and no approval request is recorded

#### Scenario: Pipeline: A tool with consequences never bypasses the gate
- **GIVEN** a gate wrapping a tool provider that offers `delete_note` (`Consequences` true)
- **WHEN** `Call` is invoked on the gate for `delete_note` with `{"path":"secret.md"}`
- **THEN** the underlying provider's `Call` is invoked zero times, one pending approval request is recorded with the
  frozen tool `delete_note` and arguments `{"path":"secret.md"}`, and the returned result states that the owner's
  confirmation was requested and the action has not run

#### Scenario: Pipeline: An unknown tool is refused without calling the provider
- **GIVEN** a gate wrapping a tool provider that offers `read_note`
- **WHEN** `Call` is invoked on the gate for `drop_db`
- **THEN** the underlying provider's `Call` is invoked zero times, no approval request is recorded, and the gate returns
  a tool result with `IsError` true naming `drop_db`

### Requirement: A pending approval is shown in the default channel
At start, the core SHALL fail if the default channel does not implement `channel.Approvals`. For each gated call, the
core SHALL append `approval.requested` addressed to the owner's account in the default channel, send a card with
`Approve` and `Reject` buttons there through `channel.Approvals`, and append `approval.shown`. An unshown card SHALL be
sent after a restart without duplication. While no decision or new owner message arrives, a pending approval SHALL never
expire.

#### Scenario: Pipeline: Start fails when the default channel does not implement approvals
- **GIVEN** an agent whose configured default channel does not implement `channel.Approvals`
- **WHEN** `Start` runs
- **THEN** `Start` fails with an error naming the default channel

#### Scenario: Pipeline: A gated tool turn records the request and delivers the card in the default channel
- **GIVEN** an agent with two channels (`secondary` without approvals, and default channel `primary` implementing
  `channel.Approvals`) and a tool `delete_note` (`Consequences` true)
- **WHEN** the owner sends a message in `secondary` and the model calls `delete_note` with `{"path":"old.md"}` and
  replies `Waiting.`
- **THEN** `delete_note` is called zero times, `Waiting.` is sent to `secondary`, the confirmation card is sent to the
  owner's address in the default channel `primary` through `channel.Approvals`, and `approval.requested` and
  `approval.shown` record `primary`

#### Scenario: Pipeline: An unsent confirmation card is sent after a restart
- **GIVEN** a journal with a finished turn holding `approval.requested` and `answer.delivered` but no `approval.shown`
- **WHEN** the agent starts and runs
- **THEN** it sends the confirmation card once, appends `approval.shown`, and invokes the underlying tool provider zero
  times

#### Scenario: Pipeline: A pending approval never expires over time
- **GIVEN** an agent with an open shown approval for `delete_note`
- **WHEN** 30 days pass on a synthetic clock with no messages and the owner then presses `Approve`
- **THEN** `delete_note` runs once with its frozen arguments and the owner receives the model's follow-up answer

### Requirement: Approving runs the frozen call once and answers from its outcome
When the owner presses `Approve` on an open card, the core SHALL append `input.received` (`"kind": "approval"`,
`"approved": true`), clear the card's buttons as `approved`, append `approval.decided`, execute the frozen `(tool,
arguments)` from `approval.requested` through the gate, append `tool.executed` with the result, and call the model with
that result to answer. On a restart after `tool.executed`, the core SHALL NOT run the tool again and SHALL resume from
the stored result.

#### Scenario: Pipeline: Pressing Approve executes the frozen arguments and answers
- **GIVEN** an agent with an open approval `1-1` for `delete_note` and frozen arguments `{"path":"old.md"}`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the card's buttons are cleared as `approved`, `delete_note` is called once with `{"path":"old.md"}`,
  `approval.decided` and `tool.executed` are recorded in the journal, and the model's answer to the outcome is delivered
  to the owner

#### Scenario: Pipeline: A restart after tool execution does not run the tool twice
- **GIVEN** a journal holding an open turn of `"kind": "approval"` (`"approved": true`) for `1-1`, with
  `approval.decided` (`"approved"`) and `tool.executed` already appended, and no `turn.finished`
- **WHEN** the agent starts and resumes that turn
- **THEN** the underlying tool provider is called zero times during the resume, and the model is called with the stored
  result from `tool.executed` and its answer is delivered once

### Requirement: Rejecting, duplicate presses and stranger presses never run the tool
When the owner presses `Reject` on an open card, the core SHALL append `input.received` (`"kind": "approval"`,
`"approved": false`), clear the buttons as `rejected`, append `approval.decided`, invoke the tool zero times, and tell
the model the owner declined. A press on a decided or unknown approval SHALL invoke the tool zero times, skip the model,
and end with `answer.withheld`. Any button press from a non-owner SHALL be ignored before the journal.

#### Scenario: Pipeline: Pressing Reject clears the card and never runs the tool
- **GIVEN** an agent with an open approval `1-1` for `delete_note`
- **WHEN** the owner presses `Reject` on `1-1`
- **THEN** the card's buttons are cleared as `rejected`, the underlying tool provider is called zero times,
  `approval.decided` holds `"status": "rejected"`, and the model receives the rejection notice

#### Scenario: Pipeline: A second button press on a decided approval does nothing
- **GIVEN** an agent where approval `1-1` has already been decided
- **WHEN** the owner presses `Approve` on `1-1` again
- **THEN** the underlying tool provider is called zero times, the engine is not called, and the duplicate turn ends with
  `answer.withheld`

#### Scenario: Pipeline: A stranger's button press is refused before the journal
- **GIVEN** an agent with an open approval `1-1` whose owner has external ID `42`
- **WHEN** the channel hands over an `Approve` press on `1-1` from sender `99`
- **THEN** the journal gains no event, the approval remains open, and the underlying tool provider is called zero times

### Requirement: A new owner message closes pending approvals as unanswered
When the core runs an owner `message` turn while approvals are open, it SHALL close every open approval without running
any tool, clear each shown card's buttons as `unanswered`, and append `approval.decided` (`"status": "unanswered"`). It
SHALL prefix the message for the model with one `[unanswered approval for <tool> (<arguments>): ...]` notice per closed
approval so Duq judges from context whether the action is no longer needed or worth asking about again.

#### Scenario: Pipeline: Sending a new message clears the old card and tells the model the owner did not answer
- **GIVEN** an agent with an open shown approval `1-1` for `delete_note` (`{"path":"old.md"}`)
- **WHEN** the owner sends the text `actually wait, what is inside old.md?` without pressing a button
- **THEN** the card's buttons are cleared as `unanswered`, `approval.decided` holds `"status": "unanswered"`,
  `delete_note` is called zero times, and the model receives the
  `[unanswered approval for delete_note ({"path":"old.md"}): the owner sent a new message without answering the confirmation prompt; the action did not run]`
  notice above `actually wait, what is inside old.md?`

#### Scenario: Pipeline: Pressing Approve on a card closed by a later message never runs the tool
- **GIVEN** an approval `1-1` for `delete_note` that was closed as `unanswered` when the owner sent a new message
- **WHEN** the owner later taps `Approve` on the old card `1-1`
- **THEN** `delete_note` is called zero times, no model call runs, and the turn closes with `answer.withheld`
