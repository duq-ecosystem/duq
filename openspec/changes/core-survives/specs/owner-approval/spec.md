## MODIFIED Requirements

### Requirement: Approve runs the frozen call once
When the owner presses `Approve` on an open card, the core SHALL append `input.received` of the kind `approval`
with `"approved": true`, remove the card's buttons, append `approval.decided` with the status `approved`, append
`tool.started`, run the tool and arguments of `approval.requested` through the gate, append `tool.executed`, and
call the model with `[approved tool <tool> (<arguments>): executed]`, or `error`, a line break and the result.
After a restart past `tool.started` the tool SHALL NOT run again.

#### Scenario: Pipeline: Pressing Approve executes the frozen arguments and answers
- **GIVEN** an agent with an open approval `1-1` for `delete_note` and frozen arguments `{"path":"old.md"}`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the card's buttons are removed, `delete_note` is called once with `{"path":"old.md"}`,
  `approval.decided` with the status `approved`, `tool.started` and `tool.executed` are recorded in the journal in
  that order, and the model's answer to the outcome is delivered to the owner in the default channel

#### Scenario: Pipeline: A restart after tool execution does not run the tool twice
- **GIVEN** a journal holding an open turn of `"kind": "approval"` (`"approved": true`) for `1-1`, with
  `approval.decided` (`"approved"`), `tool.started` and `tool.executed` already appended, and no `turn.finished`
- **WHEN** the agent starts and resumes that turn
- **THEN** the underlying tool provider is called zero times during the resume, and the model is called with the stored
  result from `tool.executed` and its answer is delivered once

#### Scenario: Pipeline: The start of an approved call is recorded before the provider is called
- **GIVEN** an agent with an open approval `1-1` for `delete_note`, whose provider reads the journal when it is
  called
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the journal the provider read ends with `tool.started` holding `{"id":"1-1"}`

#### Scenario: An approved call leaves its start before its outcome
- **GIVEN** the production installation
- **WHEN** the owner asks Duq for an action whose tool has consequences, presses `Approve`, and the table `events`
  is read with `psql`
- **THEN** the rows of the press's turn hold `tool.started` and then `tool.executed`, both with the approval's
  identifier, and the owner has Duq's answer

### Requirement: What owner-approval stores
The capability SHALL store five events as rows of the table `events`, which `telegram-text-turn` states, and no
table of its own: an approval must outlive a restart, and the journal is the one place of the conversation.
`tool.started` exists so that a call whose outcome was never recorded is known after a restart. An
`approval.decided` of the status `unshown` holds `error`. An `input.received` of the kind `approval` holds
`approval_id`, `approved` only for `Approve`, and the empty `message` every input carries. It keeps no secret.

#### Scenario: An approved call is stored as these events
- **GIVEN** a running core
- **WHEN** the model calls a tool with consequences, and the owner presses `Approve` on its card
- **THEN** the table `events` holds, of the two turns, rows whose `type` and `data` are:

```
approval.requested {"id":"<turn>-1","tool":"<tool>","description":"<card>","arguments":{...},"channel":"telegram","address":"<chat>"}
approval.shown     {"id":"<turn>-1","message_id":"<message>"}
input.received     {"kind":"approval","channel":"telegram","address":"<chat>","user":"<owner>","approval_id":"<turn>-1","approved":true,"message":{"role":"","parts":null}}
approval.decided   {"id":"<turn>-1","status":"approved"}
tool.started       {"id":"<turn>-1"}
tool.executed      {"id":"<turn>-1","tool":"<tool>","content":"<result>","is_error":false}
```

#### Scenario: Pipeline: A journal written before tool.started is read as it is
- **GIVEN** a journal whose answered turn of an approval holds `approval.decided` (`"approved"`) and `tool.executed`
  and no `tool.started`
- **WHEN** the agent starts, and the owner sends a message
- **THEN** the start succeeds, and the engine's call holds `[approved tool <tool> (<arguments>): executed]` and the
  stored result for that turn

## REMOVED Requirements

### Requirement: An approved call that cannot run fails its turn
**Reason**: a failure that reaches the model is shown to the model with its reason, and the model decides what to
do; the turn of a press whose call failed ended with `Turn failed: <error>`, no model call, and nothing of the
failure in the context of later calls.
**Migration**: the requirement `An approved call that fails is told to the model` states the new behaviour.

## ADDED Requirements

### Requirement: An approved call that fails is told to the model
When the provider returns an error, not a result, for an approved call while the core runs, the core SHALL append
`tool.executed` with `"is_error": true` and the error's text as its content, and call the model with
`[approved tool <tool> (<arguments>): error]`, a line break and that text, as for an error result. The turn SHALL
NOT fail, and the approval stays decided.

#### Scenario: Pipeline: An approved call whose provider fails is told to the model as an error
- **GIVEN** an agent with an open approval `1-1` for `delete_note` (`{"path":"old.md"}`), whose provider's `Call`
  returns the error `E`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the journal holds `tool.executed` with `{"id":"1-1","tool":"delete_note","content":"E","is_error":true}`,
  the engine is called with `[approved tool delete_note ({"path":"old.md"}): error]`, a line break and `E`, and the
  owner is sent the model's answer and no `Turn failed`

### Requirement: An approved call cut off by a stop is not run again
A turn of a press whose journal holds `tool.started` and no `tool.executed` when the core starts SHALL NOT run the
tool. The core SHALL append nothing for the call and call the model with
`[approved tool <tool> (<arguments>): interrupted]`, a line break and `The core stopped while this call ran and its
outcome was not recorded: the action may have run or not. It was not run again.` The model decides what follows.

#### Scenario: Pipeline: A call started before a stop is told to the model as interrupted
- **GIVEN** a journal holding an open turn of `"kind": "approval"` (`"approved": true`) for `1-1` of `delete_note`
  (`{"path":"old.md"}`), with `approval.decided` (`"approved"`) and `tool.started`, and no `tool.executed`
- **WHEN** the agent starts and runs
- **THEN** the underlying tool provider is called zero times, the engine is called once with a message that begins
  with `[approved tool delete_note ({"path":"old.md"}): interrupted]`, the journal gains no `tool.executed`, and the
  owner is sent the model's answer

#### Scenario: Pipeline: A later call still sees the interrupted call
- **GIVEN** a journal whose answered turn of an approval holds `tool.started` and no `tool.executed`
- **WHEN** the agent starts, and the owner sends a message
- **THEN** the engine's call holds the `interrupted` notice of that turn before the owner's message

### Requirement: A card whose buttons cannot be removed is still closed
When the removal of a card's buttons fails, for a press or for the owner's next message, the core SHALL log the
error `approval card not closed` and append `approval.decided` as if the buttons were removed: the decision is a
fact of the journal, and a press on a decided approval runs nothing. A card the owner deleted is such a card.

#### Scenario: Pipeline: A card that cannot be edited is closed by the owner's next message
- **GIVEN** an agent with an open shown approval `1-1`, and a channel whose `ResolveApproval` fails with the error
  `E`
- **WHEN** the owner sends a text
- **THEN** `Run` has not returned, the log holds one error `approval card not closed` with `E`, the journal holds
  `approval.decided` with the status `unanswered`, and the owner is sent the model's answer

#### Scenario: A card the owner deleted is closed by the next message
- **GIVEN** the production installation with a card shown to the owner and not answered
- **WHEN** the owner deletes the card's message in Telegram and then sends `hello`
- **THEN** the owner receives the answer to `hello`, the core's container was not restarted, and the journal holds
  `approval.decided` with the status `unanswered` for that card

### Requirement: A card that cannot be shown closes its approval
When the send of a card fails while the core runs, the core SHALL log the error `approval card not shown` and
append `approval.decided` with the status `unshown` and the error's text; the tool does not run. The next model
call SHALL carry, in a new engine session, the user message `[unshown approval for <tool> (<arguments>): the
confirmation prompt could not be shown to the owner: <error>; the action did not run]`.

#### Scenario: Pipeline: A card that cannot be sent is closed as unshown and told to the model
- **GIVEN** an agent whose model calls `delete_note` (`Consequences` true) with `{"path":"old.md"}`, and a channel
  whose `SendApproval` fails with the error `E`
- **WHEN** the owner sends `one` and then `two`
- **THEN** `Run` has not returned, `delete_note` is called zero times, the journal holds `approval.decided` with
  `{"id":"1-1","status":"unshown","error":"E"}` and no `approval.shown`, and the engine's call for `two` holds
  `[unshown approval for delete_note ({"path":"old.md"}): the confirmation prompt could not be shown to the owner: E; the action did not run]`
