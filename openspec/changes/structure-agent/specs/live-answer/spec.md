## REMOVED Requirements

### Requirement: Nothing of a draft is stored
**Reason**: it names a bus, and the stack has none.
**Migration**: the requirement `A draft leaves nothing in the journal` keeps the behaviour and the scenario.

## ADDED Requirements

### Requirement: A draft leaves nothing in the journal
The core SHALL keep nothing of a draft: the journal of a turn shown in drafts SHALL hold the same events as the
journal of a turn in a channel without drafts, and no table holds a draft. A draft lives in the memory of the turn's
model call and ends with it.

#### Scenario: A streamed turn leaves the usual events
- **GIVEN** a running core and the journal's latest row
- **WHEN** the owner sends `hello` and the final answer arrives after its draft
- **THEN** the table `events` holds five new rows: `input.received`, `turn.started`, `model.replied`, `turn.finished`,
  `answer.delivered`

### Requirement: live-answer is built of these packages
The capability SHALL be built of `internal/agent/live.go`, the drafter of one turn; the field `Watch` of
`engine.Request`, through which every engine adapter reports the message as it is written; the port
`channel.Drafts` and its Telegram adapter, which draws a draft and keeps Telegram's limits. The ports and the
adapters are stated by their own capabilities. The application SHALL know nothing of a platform's draft.

#### Scenario: Pipeline: A channel without drafts gets the answer alone
- **GIVEN** an agent whose channel does not implement `channel.Drafts`
- **WHEN** the owner sends a message and the model answers
- **THEN** the engine's call has no watcher, and the channel is sent the answer once

### Requirement: The drafter shows the latest report, one call at a time
`live.go` SHALL hold one drafter per model call: one goroutine that makes the draft calls, the latest reported
message under a mutex, and a channel of capacity one that says a report is not shown yet, so the engine's watcher
never blocks. The turns SHALL close the drafter once, after the model call returns and before the outcome is
written; closing waits for a draft call on its way. Its draft is `channel.Draft{Thinking, Text}`, the reasoning so
far and what `silence.go` lets be shown.

#### Scenario: Pipeline: A report during a slow draft does not block the engine
- **GIVEN** a draft call that has not returned
- **WHEN** the engine's watcher is called three times
- **THEN** each call returns at once, without waiting for the draft

### Requirement: A failed draft ends the model call by its cause
A draft that fails with anything but `channel.ErrDraftLater` SHALL cancel the context of the turn's model call with
the cause `draftError`, whose text is `the live answer could not be shown: <error>` and which unwraps to the
channel's error. The turn's failure SHALL be that cause, whatever the engine returned. `channel.ErrDraftLater` is
no failure: the next report tries again.

#### Scenario: Pipeline: A draft the platform holds back does not fail the turn
- **GIVEN** a channel whose first draft returns `channel.ErrDraftLater`
- **WHEN** the engine reports a message and then returns the answer `Hi`
- **THEN** a second draft call is made, the turn does not fail, and the owner is sent `Hi`

### Requirement: What live-answer stores
The capability SHALL store nothing: no table, no row of the journal, no secret. The identifier of a turn's draft is
the `seq` of the turn's `input.received`, which the journal already holds, so that one turn has one draft and no
identifier is zero.

#### Scenario: Pipeline: The draft of a turn is named by the turn
- **GIVEN** an agent whose channel implements `channel.Drafts`
- **WHEN** the turn whose `input.received` has the `seq` 7 runs
- **THEN** every draft call of that turn carries the identifier 7 and the address of the turn's input

### Requirement: The configuration of live-answer
`internal/agent` SHALL read no variable for a draft and SHALL hold no timer, interval or limit of one. The Telegram
adapter reads `DUQ_TELEGRAM_DRAFTS_SHORT`, `DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS`, `DUQ_TELEGRAM_DRAFTS_LONG` and
`DUQ_TELEGRAM_DRAFTS_LONG_SECONDS`, each an `environment.Positive`, refused by `internal/environment` when absent,
empty, not a number or not above zero. None has a default in code.

#### Scenario: Pipeline: A draft limit of zero stops the core
- **WHEN** the core is started with `DUQ_TELEGRAM_DRAFTS_SHORT` set to `0`
- **THEN** it exits with code 1 and standard error contains `DUQ_TELEGRAM_DRAFTS_SHORT`

### Requirement: The libraries of live-answer
The drafter SHALL use the standard library only: `context.WithCancelCause` carries a failed draft to the model
call, `sync.Mutex` guards the latest report. It is written by hand, about eighty lines, since no maintained library
shows "the latest value, one call at a time, driven by events alone"; a rate limiter would add the timer this
capability forbids.

#### Scenario: Pipeline: A failed draft ends the engine's call
- **GIVEN** an engine whose call returns only when its context ends, and a channel whose draft fails with `E`
- **WHEN** the turn of the owner's message runs
- **THEN** the engine's context ends, and the turn finishes with `the live answer could not be shown: E`

### Requirement: The budget of live-answer
Of the 1 000 lines of working code of `internal/agent`, this capability SHALL take at most 80, all of `live.go`.
Its tests in `internal/agent` SHALL take at most 90 lines. The lines of the Telegram adapter's draft and of the
engine adapters' reports are counted by their capabilities.

#### Scenario: The lines of the drafter are stated when its code changes
- **WHEN** a pull request changes `internal/agent/live.go`
- **THEN** its description states the working lines of the package before and after, the number after not above
  1 000
