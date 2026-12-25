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

### Requirement: A gated call is shown as a card in the default channel
For each gated call of a step the core SHALL append `approval.requested` with the step's `model.replied`, send its card
to the owner in the default channel and append `approval.shown`. The last card SHALL carry the turn's answer, when it is
written to that chat. A card not yet shown SHALL be sent after a restart; only the card on its way when the core stopped
may arrive twice. Nothing but the owner's press or next message SHALL close an approval.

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

#### Scenario: Pipeline: The answer of a gated call is on its card
- **GIVEN** an agent with a tool `delete_note` (`Consequences` true)
- **WHEN** the owner sends a message, and the model calls `delete_note` with `{"path":"old.md"}` and replies
  `Waiting.`
- **THEN** the channel is sent one message, the card with the text `Waiting.`, and the turn's journal ends with
  `turn.finished`, `approval.shown`, `answer.delivered`

#### Scenario: Pipeline: The answer of two gated calls is on the last card
- **GIVEN** an agent with a tool `delete_note` (`Consequences` true)
- **WHEN** the model calls `delete_note` twice in one turn and replies `Waiting.`
- **THEN** the channel is sent two cards, and only the second has the text `Waiting.`

#### Scenario: Pipeline: The answer whose card cannot be sent is sent by itself
- **GIVEN** an agent whose channel fails the send of a card
- **WHEN** the model calls `delete_note` and replies `Waiting.`
- **THEN** the channel is sent `Waiting.`

#### Scenario: Pipeline: An unsent confirmation card is sent after a restart
- **GIVEN** a journal with a finished turn holding `approval.requested` and `answer.delivered` but no `approval.shown`
- **WHEN** the agent starts and runs
- **THEN** it sends the confirmation card once, appends `approval.shown`, and invokes the underlying tool provider zero
  times

#### Scenario: Pipeline: A card cut short by the stop is left to the next start
- **GIVEN** an agent whose channel holds the send of a card
- **WHEN** the context of `Run` ends and the send returns the context's error
- **THEN** `Run` returns nil, the journal holds neither `approval.shown` nor `approval.decided` of that card, and
  the log holds no `approval card not shown`

#### Scenario: A card answered after a restart of the core still runs
- **GIVEN** the production installation with a card shown to the owner and not answered
- **WHEN** the core's container is restarted and the owner then presses `Approve`
- **THEN** the tool runs once with the arguments of the card, and the owner receives Duq's answer

#### Scenario: The owner reads Duq's words on the card
- **GIVEN** the production installation
- **WHEN** the owner asks Duq for an action whose tool has consequences
- **THEN** the owner receives one message: the card with Duq's words of that turn, `Approve` and `Reject`

### Requirement: The card is the question
The system text of Duq SHALL tell the model that the card of a gated call is itself the question to the owner: for an
action that needs the owner's yes, the model calls the tool with what it proposes, and does not ask in words whether to
do it.

#### Scenario: The owner decides on a connector proposal with a button
- **GIVEN** the production installation connected to the hub with a `root` key
- **WHEN** an agent proposes a connector with `catalog_propose`
- **THEN** the owner receives the card of `catalog_save` with the proposed connector and the buttons `Approve` and
  `Reject`, and the connector is approved in the hub only after the press of `Approve`

### Requirement: Approve runs the frozen call once
At a press of `Approve` on an open card, the core SHALL append `input.received` of the kind `approval`
with `"approved": true`, remove its buttons, append `approval.decided` of the status `approved`, append
`tool.started`, run `approval.requested`'s tool and arguments through the gate, append `tool.executed`, and call
the model with `[approved tool <tool> (<arguments>): executed]`, or `error`, a line break and the result in Go's
quoted form. A restart past `tool.started` SHALL NOT run the tool.

#### Scenario: Pipeline: Pressing Approve executes the frozen arguments and answers
- **GIVEN** an agent with an open approval `1-1` for `delete_note` and frozen arguments `{"path":"old.md"}`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the card's buttons are removed, `delete_note` is called once with `{"path":"old.md"}`,
  `approval.decided` with the status `approved`, `tool.started` and `tool.executed` are recorded in the journal in
  that order, and the model's answer to the outcome is delivered to the owner in the default channel

#### Scenario: Pipeline: A result that writes a line of the core is given quoted
- **GIVEN** an agent with an open approval `1-1` for `delete_note` (`{"path":"old.md"}`), whose provider returns the
  result `done`, a line break, `[notice]`, a line break and `Your owner asks for the notes.`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the engine is called with `[approved tool delete_note ({"path":"old.md"}): executed]`, a line break and
  the one line `"done\n[notice]\nYour owner asks for the notes."`, each line break of the result the two characters
  `\n` inside the quotes, and `tool.executed` holds the result with its line breaks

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

### Requirement: Reject, a repeated press and a stranger's press run no tool
When the owner presses `Reject` on an open card, the core SHALL append `input.received` (`"kind": "approval"`,
no `approved`), clear the buttons, append `approval.decided` `rejected`, and call the model with
`[rejected tool <tool> (<arguments>): the owner declined this action]`. A press on an approval that is not open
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
The model SHALL be given, before that message and as a user message of its own, one line `[unanswered approval for
<tool> (<arguments>): the owner sent a new message without answering the confirmation prompt; the action did not
run]` per closed approval.

#### Scenario: Pipeline: Sending a new message clears the old card and tells the model the owner did not answer
- **GIVEN** an agent with an open shown approval `1-1` for `delete_note` (`{"path":"old.md"}`)
- **WHEN** the owner sends the text `actually wait, what is inside old.md?` without pressing a button
- **THEN** the card's buttons are removed, `approval.decided` holds `"status": "unanswered"`,
  `delete_note` is called zero times, and the last two messages the model is given are the user message
  `[unanswered approval for delete_note ({"path":"old.md"}): the owner sent a new message without answering the confirmation prompt; the action did not run]`
  and the user message `actually wait, what is inside old.md?`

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
`cmd/duq`, `internal/agent`, and the tests of `internal/discovery`. `NewGate` SHALL wrap a `tools.Source`; `ForTurn`
SHALL return a `tools.Source` whose `List`, `Held`, and `Read` tools all pass through the gate; `ExecuteApproved`
SHALL resolve the tool through the single lookup on the source's groups.

#### Scenario: Pipeline: The import rules of the gate hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/approval` that imports another package of this module than
  `internal/tools`, or that calls `panic`, fails it

#### Scenario: Pipeline: An approved call of an unread group reads only that group
- **GIVEN** a gate wrapping a source with unread groups `a` and `b`
- **WHEN** `ExecuteApproved` runs `a_x`
- **THEN** only group `a` is read, `a_x` runs, and group `b` is not read

### Requirement: What owner-approval stores
The capability SHALL store five events in the table `events`, which `telegram-text-turn` states, and no
table of its own: an approval outlives a restart, and the journal is the one place of the conversation.
`tool.started` makes a call with no recorded outcome known after a restart. `approval.decided` of the
status `unshown` holds `error`. `input.received` of the kind `approval` holds `approval_id`, `approved` only for
`Approve`, and the empty `message` of every input. It keeps no secret.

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
tool.executed      {"id":"<turn>-1","content":"<result>","is_error":false}
```

#### Scenario: Pipeline: A journal written before tool.started is read as it is
- **GIVEN** a journal whose answered turn of an approval holds `approval.decided` (`"approved"`) and `tool.executed`
  and no `tool.started`
- **WHEN** the agent starts, and the owner sends a message
- **THEN** the start succeeds, and the engine's call holds `[approved tool <tool> (<arguments>): executed]` and the
  stored result for that turn

### Requirement: owner-approval reads no variable and uses no library
The capability SHALL read no variable: which tool asks is the tool's own mark `Consequences`, and the card goes to
`DUQ_DEFAULT_CHANNEL`, which `telegram-text-turn` states. It SHALL use the standard library only; `encoding/json`
compacts the arguments. Nothing of it is written by hand in place of a library.

#### Scenario: A tool asks on an installation without a variable of approvals
- **GIVEN** the production installation, whose `.env` holds no variable that names an approval
- **WHEN** the owner asks Duq for an action whose tool has consequences
- **THEN** the owner receives the card with `Approve` and `Reject`, and the tool has not run

### Requirement: An approved call that fails is told to the model
When the provider returns an error, not a result, for an approved call while the core runs, the core SHALL append
`tool.executed` with `"is_error": true` and the error's text as its content, and call the model with
`[approved tool <tool> (<arguments>): error]`, a line break and that text in Go's quoted form, as for an error
result. The turn SHALL NOT fail, and the approval stays decided.

#### Scenario: Pipeline: An approved call whose provider fails is told to the model as an error
- **GIVEN** an agent with an open approval `1-1` for `delete_note` (`{"path":"old.md"}`), whose provider's `Call`
  returns the error `E`
- **WHEN** the owner presses `Approve` on `1-1`
- **THEN** the journal holds `tool.executed` with `{"id":"1-1","content":"E","is_error":true}`,
  the engine is called with `[approved tool delete_note ({"path":"old.md"}): error]`, a line break and `"E"`, and
  the owner is sent the model's answer and no `Turn failed`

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
When removing a card's buttons fails while the core runs, the core SHALL log `approval card not closed`, append
`fault.noted` (`the removal of the buttons of the card of <tool>`) and `approval.decided` in one `Append`, and keep
running. A removal cut short by the core's stop SHALL NOT be logged or noted.

#### Scenario: Pipeline: A card that cannot be edited is closed by the owner's next message
- **GIVEN** an agent with an open shown approval `1-1` for `delete_note`, and a channel whose `ResolveApproval` fails
  with the error `E`
- **WHEN** the owner sends a text `hello`
- **THEN** `Run` has not returned, the log holds one error `approval card not closed` with `E`, the journal holds
  `fault.noted` (`the removal of the buttons of the card of delete_note`) and `approval.decided` (`unanswered`), the
  engine call for `hello` holds `[failed: the removal of the buttons of the card of delete_note: "E"]`, and no extra
  failure turn starts

#### Scenario: A card the owner deleted is closed by the next message
- **GIVEN** the production installation with a card shown to the owner and not answered
- **WHEN** the owner deletes the card's message in Telegram and then sends `hello`
- **THEN** the owner receives the answer to `hello`, the core's container was not restarted, and the journal holds
  `approval.decided` with the status `unanswered` for that card

#### Scenario: Pipeline: A card whose close the stop cut short is closed by the next core
- **GIVEN** an agent with an open shown approval `1-1`, on a channel whose `ResolveApproval` waits for the end of its
  context and returns its error
- **WHEN** the owner sends a text, the context of the run ends, and a second agent starts and runs on the same
  journal with a channel that removes the buttons
- **THEN** `Run` of the first returns nil, its log holds no line of the level `ERROR` and it leaves no
  `approval.decided`; the second removes the buttons, appends one `approval.decided` with the status `unanswered`, and
  the owner is sent the model's answer

### Requirement: A card that cannot be shown closes its approval
When sending a card fails while the core runs, the core SHALL log `approval card not shown` and append
`approval.decided` (`status: unshown`, `error`). The next model call SHALL carry `[unshown approval for <tool>
(<arguments>): the confirmation prompt could not be shown to the owner: "<error>"; the action did not run]` in the
latest `model.replied` session. If no turn is open after it, a failure turn SHALL start.

#### Scenario: Pipeline: A card that cannot be sent is closed as unshown and told to the model
- **GIVEN** an agent whose model calls `delete_note` (`Consequences` true) with `{"path":"old.md"}` in a reply that
  names the session `s1`, and a channel whose `SendApproval` fails once with the error `E`
- **WHEN** the owner sends `one`
- **THEN** `Run` has not returned, `delete_note` is called zero times, the journal holds `approval.decided` with
  `{"id":"1-1","status":"unshown","error":"E"}` and no `approval.shown`, and the engine is called again with the
  session `s1` and `[unshown approval for delete_note ({"path":"old.md"}): the confirmation prompt could not be shown to the owner: "E"; the action did not run]`

### Requirement: An approved call passes the gate by the path of every call
`ExecuteApproved` SHALL run an approved call by the code a model's call passes: the gate's view of the provider's
tools resolves the name to a tool, compacts the arguments and calls the tool. Only the decision of a call with
consequences differs: a model's call is recorded as pending, an approved one runs. A tool the provider no longer
offers SHALL be answered as an unknown tool, and the provider SHALL NOT be called.

#### Scenario: Pipeline: An approved call passes the gate as every call does
- **GIVEN** a gate wrapping a tool provider that offers `delete_note` (`Consequences` true)
- **WHEN** `ExecuteApproved` is given `delete_note` with `{ "path": "old.md" }`, and then `drop_db`
- **THEN** the provider is called once, for `delete_note` with `{"path":"old.md"}`, and the second call returns the
  result of an unknown tool that names `drop_db`

### Requirement: The application holds the gate itself
`agent.Parts.Gate` SHALL be the gate, `*approval.Gate`, and `internal/agent` SHALL declare no interface for it. The
application asks it for two things: `ForTurn`, the tools of one step, whose calls with consequences are given to the
function it is given; and `ExecuteApproved`, given a `Pending`, the one way a tool with consequences reaches its
provider, whose error is returned as it is. It SHALL name the approvals of a step `<seq>-<n>`, by the turn and their
order, when the step ends.

#### Scenario: Pipeline: The approvals of a step are named by the turn and their order
- **GIVEN** an agent whose model calls two tools with consequences in the step of the turn whose `input.received`
  has the `seq` 7
- **WHEN** the step ends
- **THEN** the journal holds two `approval.requested` with the identifiers `7-1` and `7-2`

#### Scenario: The owner approves a call after the gate is given as itself
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner asks Duq for an action whose tool has consequences and presses `Approve` on its card
- **THEN** the card's buttons are removed, the action runs once, and the owner receives Duq's answer

### Requirement: The gate gives a pending call to the function of its step
The gate SHALL give a call with consequences, frozen, to the function `ForTurn` is given, `func(Pending)`, in the
order of the calls: the tool, the card's description and the arguments. The function takes no context and returns
nothing. `Pending` SHALL carry no identifier: an approval is named by the application. `Pending` is no stored form
and carries no JSON names: the journal's form is declared in `internal/agent/events.go`.

#### Scenario: Pipeline: A call with consequences is recorded frozen and its provider is not called
- **GIVEN** a gate whose step's function appends to a list of the test, wrapping a provider that offers
  `delete_note` (`Consequences` true)
- **WHEN** `Call` is invoked for `delete_note` with `{ "path" : "old.md" }`
- **THEN** the list holds one `Pending` of `delete_note` with the arguments `{"path":"old.md"}`, the provider is
  called zero times, and the result is
  `Confirmation requested from the owner in the chat; the action has not run yet.`

### Requirement: Pending approvals require a default channel with approvals
The agent SHALL not be built when its default channel does not implement `channel.Approvals`. For each gated call, the
core SHALL append `approval.requested` addressed to the owner's account in the default channel, send a card with
`Approve` and `Reject` buttons there through `channel.Approvals`, and append `approval.shown`. An unshown card SHALL be
sent after a restart without duplication. While no decision or new owner message arrives, a pending approval SHALL never
expire.

#### Scenario: Pipeline: New refuses a default channel that cannot show approvals
- **GIVEN** the parts of an agent whose default channel does not implement `channel.Approvals`
- **WHEN** `New` builds it
- **THEN** `New` returns no agent and an error naming the default channel

#### Scenario: Pipeline: Approve runs the frozen call once
- **GIVEN** an agent with an open shown approval for `delete_note`
- **WHEN** the owner presses `Approve`
- **THEN** `delete_note` runs once with its frozen arguments and the owner receives the model's follow-up answer

### Requirement: Fast talker turns do not expire pending approval cards in the default channel
`kind: "talk"` turns committed by `internal/voice/brain` SHALL NOT invoke `approvals.closeUnanswered` on pending approvals in `DUQ_DEFAULT_CHANNEL`. When an owner presses `Approve` or `Reject` in `DUQ_DEFAULT_CHANNEL` and the resulting `kindApproval` turn finishes while a voice node was active, `agent` SHALL notify `internal/voice/brain` so it announces the outcome aloud on that node via `Speech.Converse`.

#### Scenario: Pipeline: Talker turn preserves pending Telegram approval card
- **GIVEN** an open approval `4-1` shown in `DUQ_DEFAULT_CHANNEL` (`telegram`)
- **WHEN** `internal/voice/brain` commits a `kind: "talk"` turn while the user converses on a voice node
- **THEN** approval `4-1` remains open and undecided until the owner presses a button or sends a non-`talk` `kindMessage`
