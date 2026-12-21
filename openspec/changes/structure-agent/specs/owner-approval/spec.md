## REMOVED Requirements

### Requirement: A pending approval is shown in the default channel
**Reason**: the check of the default channel belongs to the building of the application, not to its start, and the
scenario of thirty days on a synthetic clock tests a timer that does not exist.
**Migration**: the requirement `A gated call is shown as a card in the default channel` keeps the behaviour.

### Requirement: Approving runs the frozen call once and answers from its outcome
**Reason**: it says the card's buttons are cleared "as approved"; a channel only removes the buttons, and the
status is a fact of the journal.
**Migration**: the requirement `Approve runs the frozen call once` keeps the behaviour and both scenarios.

### Requirement: Rejecting, duplicate presses and stranger presses never run the tool
**Reason**: it says the buttons are cleared "as rejected", and does not say which events a press on a closed card
leaves.
**Migration**: the requirement `Reject, a repeated press and a stranger's press run no tool` keeps the behaviour
and the three scenarios.

### Requirement: A new owner message closes pending approvals as unanswered
**Reason**: it says the buttons are cleared "as unanswered"; the status is a fact of the journal alone.
**Migration**: the requirement `The owner's next message closes the open approvals as unanswered` keeps the
behaviour and both scenarios.

## ADDED Requirements

### Requirement: A gated call is shown as a card in the default channel
For each gated call of a step the core SHALL append `approval.requested`, addressed to the owner's account in the
default channel, together with the step's `model.replied`; after the turn's answer it SHALL send the card there
through `channel.Approvals` and append `approval.shown`. A card not yet shown SHALL be sent after a restart, once.
Nothing but the owner's press or the owner's next message SHALL close an approval: there is no timer.

#### Scenario: Pipeline: An agent is not built on a default channel without approvals
- **GIVEN** parts whose default channel `plain` does not implement `channel.Approvals`
- **WHEN** `agent.New` is called
- **THEN** it fails with `the default channel plain does not support approvals`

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

### Requirement: Approve runs the frozen call once
When the owner presses `Approve` on an open card, the core SHALL append `input.received` of the kind `approval`
with `"approved": true`, remove the card's buttons, append `approval.decided` with the status `approved`, run the
tool and arguments of `approval.requested` through the gate, append `tool.executed`, and call the model with
`[approved tool <tool> (<arguments>): executed]`, or `error`, a line break and the result. After a restart past
`tool.executed` the tool SHALL NOT run again.

#### Scenario: Pipeline: Pressing Approve executes the frozen arguments and answers
- **GIVEN** an agent with an open approval `1-1` for `delete_note` and frozen arguments `{"path":"old.md"}`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the card's buttons are removed, `delete_note` is called once with `{"path":"old.md"}`,
  `approval.decided` with the status `approved` and `tool.executed` are recorded in the journal, and the model's
  answer to the outcome is delivered to the owner in the default channel

#### Scenario: Pipeline: A restart after tool execution does not run the tool twice
- **GIVEN** a journal holding an open turn of `"kind": "approval"` (`"approved": true`) for `1-1`, with
  `approval.decided` (`"approved"`) and `tool.executed` already appended, and no `turn.finished`
- **WHEN** the agent starts and resumes that turn
- **THEN** the underlying tool provider is called zero times during the resume, and the model is called with the stored
  result from `tool.executed` and its answer is delivered once

### Requirement: Reject, a repeated press and a stranger's press run no tool
When the owner presses `Reject` on an open card, the core SHALL append `input.received` (`"kind": "approval"`,
without `approved`, which reads as false), remove the buttons, append `approval.decided` with the status `rejected`, and call the model
with `[rejected tool <tool> (<arguments>): the owner declined this action]`. A press on an approval that is not open
SHALL call no tool and no model: its turn is `turn.started`, `turn.finished`, `answer.withheld`. A press of
anyone but the owner SHALL be ignored, unstored.

#### Scenario: Pipeline: Pressing Reject clears the card and never runs the tool
- **GIVEN** an agent with an open approval `1-1` for `delete_note`
- **WHEN** the owner presses `Reject` on `1-1`
- **THEN** the card's buttons are removed, the underlying tool provider is called zero times,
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

### Requirement: The owner's next message closes the open approvals as unanswered
Before the model call of a turn of the owner's message, the core SHALL close every open approval without running a
tool: remove the buttons of its card, and append `approval.decided` with the status `unanswered`.
The message the model sees SHALL begin with one line `[unanswered approval for <tool> (<arguments>): the owner sent
a new message without answering the confirmation prompt; the action did not run]` per closed approval.

#### Scenario: Pipeline: Sending a new message clears the old card and tells the model the owner did not answer
- **GIVEN** an agent with an open shown approval `1-1` for `delete_note` (`{"path":"old.md"}`)
- **WHEN** the owner sends the text `actually wait, what is inside old.md?` without pressing a button
- **THEN** the card's buttons are removed, `approval.decided` holds `"status": "unanswered"`,
  `delete_note` is called zero times, and the model receives the
  `[unanswered approval for delete_note ({"path":"old.md"}): the owner sent a new message without answering the confirmation prompt; the action did not run]`
  notice above `actually wait, what is inside old.md?`

#### Scenario: Pipeline: Pressing Approve on a card closed by a later message never runs the tool
- **GIVEN** an approval `1-1` for `delete_note` that was closed as `unanswered` when the owner sent a new message
- **WHEN** the owner later taps `Approve` on the old card `1-1`
- **THEN** `delete_note` is called zero times, no model call runs, and the turn closes with `answer.withheld`

### Requirement: The gate freezes the arguments of a call
The gate SHALL pass on and record a call's arguments as compact JSON, `{}` for none, by `tools.Arguments`.
Arguments that are not JSON SHALL be answered with the error result `invalid arguments for tool "<name>": <error>`,
nothing called or recorded. For a tool with a `Card`, the pending call SHALL hold the card's text as description
and the card's frozen arguments; a card's refusal SHALL be answered as an error result, and a card's error SHALL
be returned as the call's error.

#### Scenario: Pipeline: Arguments that are not JSON are refused by the gate
- **GIVEN** a gate wrapping a provider that offers `delete_note` (`Consequences` true)
- **WHEN** `Call` is invoked for `delete_note` with `{"path":`
- **THEN** the result is an error that starts with `invalid arguments for tool "delete_note": `, the provider is
  called zero times and nothing is recorded

#### Scenario: Pipeline: A call without arguments is frozen as an empty object
- **GIVEN** a gate wrapping a provider that offers `delete_note` (`Consequences` true)
- **WHEN** `Call` is invoked for `delete_note` with no arguments
- **THEN** the recorded pending call holds the arguments `{}`

### Requirement: An approved call that cannot run fails its turn
When the provider returns an error, not a result, for an approved call, the core SHALL finish the turn of the press
with that error, append no `tool.executed`, call no model, and send `Turn failed: <error>` to the owner in the
default channel. The approval stays decided: a later press on its card is a press on an approval that is not open.

#### Scenario: Pipeline: An approved call whose provider fails is told as a failed turn
- **GIVEN** an agent with an open approval `1-1` for `delete_note`, whose provider's `Call` returns the error `E`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the journal holds `approval.decided` and a `turn.finished` with the error `E` and no `tool.executed`,
  the engine is not called, and the owner is sent `Turn failed: E`

### Requirement: owner-approval is built of these packages
The capability SHALL be built of `internal/approval`, the gate every tool call passes; `internal/agent`, whose
`approval.go` shows and closes the cards and runs an approved call, whose `events.go` holds the four events and
whose `context.go` writes the notices; the port `channel.Approvals`, stated by its capability; and `cmd/duq`, which
wraps the tools' provider in the gate once.

#### Scenario: Pipeline: A tool found by a search passes the gate as the tool it names
- **GIVEN** an agent whose tools are wrapped by the discovery over the gate, with a deferred tool `notes_delete`
  (`Consequences` true)
- **WHEN** the model calls `tool_call` naming `notes_delete`
- **THEN** `notes_delete` is called zero times, and one pending call of `notes_delete` is recorded

### Requirement: The package internal/approval
`internal/approval` SHALL import the standard library and `internal/tools` only, and SHALL be imported only by
`cmd/duq`, which builds the gate, and by `internal/agent`, for `Pending` and `Recorder`. It offers
`NewGate(inner tools.Provider) *Gate`, `(*Gate).ForTurn` and `(*Gate).ExecuteApproved`, and holds no state between
steps. It SHALL call `panic` nowhere: `ForTurn` checks neither argument, its one caller gives both.

#### Scenario: Pipeline: The import rules of the gate hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/approval` that imports another package of this module than
  `internal/tools`, or that calls `panic`, fails it

### Requirement: The port agent.Gate
The application SHALL reach the gate through `agent.Gate`:
`ForTurn(rec approval.Recorder, nextID func() string) tools.Provider`, the tools of one step, whose calls with
consequences are recorded to `rec`, each named by `nextID`; and
`ExecuteApproved(ctx context.Context, p approval.Pending) (tools.Result, error)`, the one way a tool with
consequences reaches its provider. It names no error: a provider's error is returned as it is.

#### Scenario: Pipeline: The approvals of a step are named by the turn and their order
- **GIVEN** an agent whose model calls two tools with consequences in the step of the turn whose `input.received`
  has the `seq` 7
- **WHEN** the step ends
- **THEN** the journal holds two `approval.requested` with the identifiers `7-1` and `7-2`

### Requirement: The port approval.Recorder
The gate SHALL record a pending call through `approval.Recorder`:
`Record(ctx context.Context, p Pending) error`, where
`Pending{ID, Tool, Description string; Arguments json.RawMessage}` is the frozen call. An error of `Record` SHALL
be returned as the call's error. `Pending` is no stored form and carries no JSON names: the journal's form is
declared in `internal/agent/events.go`.

#### Scenario: Pipeline: A recorder that fails fails the call
- **GIVEN** a gate whose recorder returns the error `E`, wrapping a provider that offers `delete_note`
  (`Consequences` true)
- **WHEN** `Call` is invoked for `delete_note`
- **THEN** it returns the error `E`, and the provider is called zero times

### Requirement: What owner-approval stores
The capability SHALL store four events as rows of the table `events`, which `telegram-text-turn` states, and no
table of its own: an approval must outlive a restart, and the journal is the one place of the conversation. An
`input.received` of the kind `approval` holds `approval_id`, `approved` only for `Approve` (absent reads as false),
and the empty `message` `{"role":"","parts":null}` that every row of `input.received` carries; a row stored so
SHALL be read as it is. It keeps no secret.

#### Scenario: An approved call is stored as these events
- **GIVEN** a running core
- **WHEN** the model calls a tool with consequences, and the owner presses `Approve` on its card
- **THEN** the table `events` holds, of the two turns, rows whose `type` and `data` are:

```
approval.requested {"id":"<turn>-1","tool":"<tool>","description":"<card>","arguments":{...},"channel":"telegram","address":"<chat>"}
approval.shown     {"id":"<turn>-1","message_id":"<message>"}
input.received     {"kind":"approval","channel":"telegram","address":"<chat>","user":"<owner>","approval_id":"<turn>-1","approved":true,"message":{"role":"","parts":null}}
approval.decided   {"id":"<turn>-1","status":"approved"}
tool.executed      {"id":"<turn>-1","tool":"<tool>","content":"<result>","is_error":false}
```

### Requirement: owner-approval reads no variable and uses no library
The capability SHALL read no variable: which tool asks is the tool's own mark `Consequences`, and the card goes to
`DUQ_DEFAULT_CHANNEL`, which `telegram-text-turn` states. It SHALL use the standard library only; `encoding/json`
compacts the arguments. Nothing of it is written by hand in place of a library.

#### Scenario: A tool asks on an installation without a variable of approvals
- **GIVEN** the production installation, whose `.env` holds no variable that names an approval
- **WHEN** the owner asks Duq for an action whose tool has consequences
- **THEN** the owner receives the card with `Approve` and `Reject`, and the tool has not run

### Requirement: The budget of owner-approval
Working code (no blanks, no comments) SHALL be at most: `internal/approval` 80 lines; of the 1 000 of
`internal/agent`, 225 (`approval.go` 100, 105 of `events.go`, 20 of `context.go`). Tests SHALL be at most:
`internal/approval` 80 lines; in `internal/agent` 220.

#### Scenario: The lines of the approvals are stated when their code changes
- **WHEN** a pull request changes `internal/approval` or `internal/agent/approval.go`
- **THEN** its description states the working lines and the tests' lines of each changed package before and after,
  none after above its number here
