## Context

`ledger.load` reads the journal once, in `Agent.Start`. `state.open` holds the turns that are not closed. The
runner, `turns`, takes the channel of a turn from `turns.channels` and the command from `turns.commands`.

## Decisions

- **D-1. One check, at the start.** `ledger.load` takes a function and gives it every open turn after the journal
  is read; the first error is the error of `load` and of `Start`. The function is `Agent.runnable`: the channel of
  the turn's input is among the channels of the core, and, for an input of the kind `command`, its command is among
  the commands. This is the one check this change names. It is not repeated when the journal is read again while
  the core runs: every input appended then comes from `intake` or from `place.input`, which name only what the core
  has.
- **D-2. The runner looks nothing up twice.** `turns.deliverAnswer` and `turns.command` index their maps without a
  second check.
- **D-3. The errors keep their texts.** `turn <origin> names the channel "<name>", which the core does not run` and
  `turn <origin> names the command "<name>", which the core does not have`. `cmd/duq` returns the error of `Start`
  as the error of the core, as it returned the error of `Run`.

## Structure

`internal/agent` alone. `ledger.go`: `load` with the check. `agent.go`: `runnable`, and `Start` gives it to `load`.
`command.go`, `turns.go`: the lookups without an error. No port, package or library changes.

## Alternatives refused

- **Check in the fold of `input.received`.** Refused: the fold reads the journal and knows nothing of the channels,
  and an input appended while the core runs cannot fail the check.
- **Check where the step starts.** Refused: the turns before it would run first, and the delivery would need the
  same check again for a finished turn.
