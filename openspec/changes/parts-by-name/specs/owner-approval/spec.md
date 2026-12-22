## MODIFIED Requirements

### Requirement: A gated call is shown as a card in the default channel
For each gated call of a step the core SHALL append `approval.requested`, addressed to the owner's account in the
default channel, together with the step's `model.replied`; after the turn's answer it SHALL send the card there
through `channel.Approvals` and append `approval.shown`. A card not yet shown SHALL be sent after a restart, once.
Nothing but the owner's press or the owner's next message SHALL close an approval: there is no timer.

#### Scenario: Pipeline: An agent is not built on a default channel without approvals
- **GIVEN** parts whose default channel `plain` does not implement `channel.Approvals`
- **WHEN** `agent.New` is called
- **THEN** it fails with `agent: the default channel plain does not support approvals`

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

#### Scenario: A card answered after a restart of the core still runs
- **GIVEN** the production installation with a card shown to the owner and not answered
- **WHEN** the core's container is restarted and the owner then presses `Approve`
- **THEN** the tool runs once with the arguments of the card, and the owner receives Duq's answer
