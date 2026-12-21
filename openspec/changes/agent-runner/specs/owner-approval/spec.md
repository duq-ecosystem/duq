## ADDED Requirements

### Requirement: Every pending approval is shown in the default channel
The agent SHALL not be built when its default channel does not implement `channel.Approvals`. For each gated call, the
core SHALL append `approval.requested` addressed to the owner's account in the default channel, send a card with
`Approve` and `Reject` buttons there through `channel.Approvals`, and append `approval.shown`. An unshown card SHALL be
sent after a restart without duplication. While no decision or new owner message arrives, a pending approval SHALL never
expire.

#### Scenario: Pipeline: New refuses a default channel that cannot show approvals
- **GIVEN** the parts of an agent whose default channel does not implement `channel.Approvals`
- **WHEN** `New` builds it
- **THEN** `New` returns no agent and an error naming the default channel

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

## REMOVED Requirements

### Requirement: A pending approval is shown in the default channel

**Reason**: it refused a default channel that cannot show approvals when the agent started; the agent is now refused
when it is built (`agent-runner` D-9).

**Migration**: the requirement `Every pending approval is shown in the default channel` keeps its other scenarios.
