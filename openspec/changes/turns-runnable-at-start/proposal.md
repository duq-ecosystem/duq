## Why

A turn the core cannot run was found late. The journal may hold an open turn of a channel the core no longer runs,
or of a command it no longer has: the input was written by an earlier configuration. The runner looked the channel
up only when it delivered the turn's answer, `turns.deliverAnswer`, so for a turn not yet answered it first called
the model, kept the reply, and then stopped the core with `turn <origin> names the channel "<name>", which the core
does not run`; the next start stopped at the same turn. The command was looked up in the step of its turn, after
every turn before it had run.

The origin is the start: it is the one moment at which a turn can name what this core does not have. An input
received while the core runs is kept by `intake` with the name of the channel that handed it over, and as a command
only when the core has the command; the core's own inputs name the default channel, which `agent.New` checks.

Nothing the owner observes changes: the core did not serve with such a journal before and does not now. It now
refuses before it calls a model or sends anything.

## What Changes

- `Agent.Start` asks every open turn the journal holds, through `ledger.load`, whether the core runs its channel
  and, for a turn of a command, has its command, and fails with the first error. The texts of the two errors are
  as they were.
- Deleted: the lookup with an error in `turns.deliverAnswer` and the two in `turns.command`. The runner takes the
  channel and the command of a turn by name.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `start-signal`: `A command the core's end cut short is run again` — a command the core does not have is the
  error of the start, not of the runner.
- `telegram-text-turn`: a requirement of the start for an open turn of a channel the core does not run, which no
  requirement stated.

## Requirements of open changes this change builds on

`A command the core's end cut short is run again` of `start-signal` was written by `commands-are-inputs`, which is
merged and not yet archived. It is taken here as that change left it. This change is archived after it.

## Impact

- Code: `internal/agent/{agent,ledger,command,turns}.go`.
- Stored: nothing changes. No dependency, process or table is added.

## Deliberately absent

- An approval whose card was shown in a channel the core no longer runs does not stop the start: its card cannot
  be cleared, which is logged, and the approval is closed all the same, as `owner-approval` states.
- A turn already closed is not checked: nothing of it is run or sent.
- Nothing removes or skips a turn the core cannot run. The owner adds the channel again or repairs the journal.
