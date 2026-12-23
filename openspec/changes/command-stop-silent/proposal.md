## Why

A defect met on the production installation, version 0.3.5.1. The owner sends `/connect` with the address of a
server that answers nothing, and the core is restarted before the reply. The core that stops logs
`ERROR reply not sent` with `context canceled`, although nothing is lost: the next core runs the command again
(`start-signal`, `A command the core's end cut short is run again`) and the owner gets the one reply. By
`telegram-text-turn`, `A reply of the core that cannot be sent is logged`, that error says that the message counts
as handled, which is false here. An ordinary restart logs an error nobody has to act on.

The root cause: `turns.command` (`internal/agent/command.go`) reads every failure of a command and of its reply as
an outcome. A failure the core's stop brought is none: the turn stays open in the journal. The same reading logs
`command failed` for a command whose `Run` returns an error because its context ended. The other sends of the
runner, of an answer and of a card, already leave a send cut short by the stop out of the log.

## What Changes

- A command's reply that fails once the core stops is not logged.
- A command whose `Run` returns an error once the core stops is not logged as `command failed`, and its failure is
  not told to the owner.
- Everything else is logged as before: a command and its reply that fail while the core runs, and the stranger's
  and the fixed reply whenever they fail, as no core sends them again.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: `A reply of the core that cannot be sent is logged` names the reply the stop cut short.
- `start-signal`: `A failure of a command is told and ends nothing` holds while the core runs, and `The core's stop
  ends a running command` says that such a command leaves no error in the log.

## Requirements of open changes this change builds on

The two requirements of `start-signal` are those of `commands-are-inputs`, unarchived on `master`, whose text this
change takes and which is archived before it. No open change modifies the requirement of `telegram-text-turn`: its
text is that of `openspec/specs/`.

## Impact

Code: `internal/agent/command.go` (`turns.command`, `reply`) and `internal/agent/intake.go` (the two replies that
are not a command's).

Stored: nothing changes.

Dependencies: none added, none removed.

Deliberately absent:

- No line of another level in place of the error: the journal and the log of the next core tell what became of the
  command.
- No reading of the error by its kind: `context.Canceled` of a command's own context, while the core runs, is a
  failure like any other.
