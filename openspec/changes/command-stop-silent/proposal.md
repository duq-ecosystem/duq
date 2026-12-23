## Why

A defect met on the production installation, version 0.3.5.1. The owner sends `/connect` with the address of a
server that answers nothing, and the core is restarted before the reply. The core that stops logs
`ERROR reply not sent` with `context canceled`, although nothing is lost: the next core runs the command again
(`start-signal`, `A command the core's end cut short is run again`) and the owner gets the one reply. By
`telegram-text-turn`, `A reply of the core that cannot be sent is logged`, that error says that the message counts
as handled, which is false here. An ordinary restart logs an error nobody has to act on.

The root cause: `turns.command` (`internal/agent/command.go`) reads every failure of a command and of its reply as
an outcome. A failure the core's stop brought is none: the turn stays open in the journal. The same reading logs
`command failed` for a command whose `Run` returns an error because its context ended.

`approvals.decide` (`internal/agent/approval.go`) has the same defect: when the core stops while the buttons of an
approval card are being removed, it logs `approval card not closed`, the decision is not appended, and the next core
closes the card again. The other two errors of the runner, `answer not delivered` and `approval card not shown`, are
logged only once the journal holds the outcome, so a stop never logs them.

## What Changes

- A command's reply that fails once the core stops is not logged.
- A command whose `Run` returns an error once the core stops is not logged as `command failed`, and its failure is
  not told to the owner.
- A removal of a card's buttons that fails once the core stops is not logged.
- Everything else is logged as before: what fails while the core runs, and the stranger's
  and the fixed reply whenever they fail, as no core sends them again.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: `A reply of the core that cannot be sent is logged` names the reply the stop cut short.
- `start-signal`: `A failure of a command is told and ends nothing` holds while the core runs, and `The core's stop
  ends a running command` says that such a command leaves no error in the log.
- `owner-approval`: `A card whose buttons cannot be removed is still closed` names the removal the stop cut short.

## Requirements of open changes this change builds on

The two requirements of `start-signal` are those of `commands-are-inputs`, unarchived on `master`, whose text this
change takes and which is archived before it. No open change modifies the requirements of `telegram-text-turn` and
`owner-approval`: their text is that of `openspec/specs/`.

## Impact

Code: `internal/agent/command.go` (`turns.command`, `reply`), `internal/agent/intake.go` (the two replies that are
not a command's) and `internal/agent/approval.go` (`approvals.decide`).

Stored: nothing changes.

Dependencies: none added, none removed.

Deliberately absent:

- No line of another level in place of the error: the journal and the log of the next core tell what became of the
  command or the card.
- No reading of the error by its kind: `context.Canceled` of a command's own context, while the core runs, is a
  failure like any other.
