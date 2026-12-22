## Why

Work is done inside the channel's reception. `intake.accept` is what a channel calls to hand a message over, and
what confirms the message to the platform; for a command of the core and for a press on a choice it is also the
place where the command does its work, in the goroutine of `Receive`. Three findings of the audit of 2026-12-22
have this one origin:

- **F161.** While `/key`, `/connectors`, `/connect` or `/engine` runs, up to `DUQ_CONNECTORS_TIMEOUT` or for the
  length of a switch, the channel takes nothing: no message and no press on an approval card.
- **F194.** The error of a command is returned as the error of the reception. A command that returns
  `context.Canceled` of a context of its own ends `Receive`, and `Run` reads that error as the core's stop: the core
  stays healthy and takes nothing any more. One such path is in the code: `exchange` of the connectors' manager
  turns its start limit into the cancellation of the context its store is called in.
- **F195, F197.** A mutex of the process, `SignIns.one`, held over the network exchange of every sign-in, stands in
  for a fact of the store, and its `Lock` does not end with the request. `SignIns.stops` keeps an entry for every
  connector ever signed in to or removed.

The audit's repair of F194 in `Run` (an error is the stop when it is `context.Canceled` and the context has ended)
is not taken: it is the decision by the moment that `send-outcome` removed (its D-5). With the origin removed, no
error of a command reaches `Run`, and the rule of `Run` stays as it is.

## What Changes

- **A command stands in the same queue as the messages.** The reception appends one event of the command to the
  journal, `command.received` (its channel, its address and the command's name, never a word of it), keeps the
  words in memory under the call's identifier, and returns. The runner, the one reader of the journal's order, runs
  the command when it reaches the event, between turns, and appends `command.ended`. A press on a choice goes the
  same way. No goroutine is added.
- **Messages are taken at once.** A message and a press on an approval card sent while a command runs are appended
  to the journal at once, as they are during a turn.
- **BREAKING** (what the owner observes): a command sent during a turn is answered after the turn's answer; a
  message sent while a command runs is answered after the command. Before, a command was answered during a turn.
- **A command's failure is its own.** An error of `Run` is logged with its message and its command and told to the
  owner as `/<name> failed: <error>`; the command is ended and the runner goes on. It is the error of neither the
  runner nor the reception, whatever error it is.
- **Nothing is run twice.** The event has the origin of its message, so a message the platform delivers twice is a
  repeat, as it is for an input. A core that starts and finds a command without an end has no words of it: it
  tells the owner `/<name> was not finished: Duq restarted. Send it again.` and ends the command.
- **The engine command answers a switch after the restart.** A command may offer `command.Resumer`: the runner
  then asks it, in place of the fixed text, to answer a call the core's end cut short. The engine command answers
  with the engine the core runs on and the choices of the others.
- **BREAKING** (what the owner observes): after a switch, `Engine: <name>` of the new core carries the buttons of
  the other engines, as the answer to `/engine` does. A core that was restarted during a switch without being
  switched answers `Engine: <the engine it still runs on>`; before, it tried the switch again. Any other command
  the core's end cut short is told as not finished; before, the platform delivered its message again and it ran
  again.
- **BREAKING** for the port `command.Command`: an error of `Run` no longer leaves the message unaccepted; the
  optional interface `command.Resumer` is added.
- **The store decides whose sign-in stands.** `Store.SetSignIn` with a link keeps it unless the row holds one, and
  returns the link the row holds. A sign-in whose link was not kept answers its request with the link that stands
  and ends, writing and telling nothing. `SignIns.one` goes: nothing waits for a place, and a request waits only
  for the first answer of its own sign-in, which ends with its context.
- **`SignIns` holds only waits under way.** A wait takes itself out when it ends; a removal ends every wait of its
  connector.
- **The start limit of a sign-in bounds what is asked of the server only.** It is stopped when the server gave the
  link, before the store is written: no call of the store runs in a context the start limit can end, so the limit
  ends a sign-in in one way, `its sign-in did not start in time`.
- Removed: the run of a command inside `accept`; the path "error of a command, error of `accept`, end of
  `Receive`"; the return of the context's error by the engine command; `SignIns.one`; `SignIns.replace` and the end
  of the last wait at the beginning of the next; the entries of ended waits.

## Decisions for the lead

None is open. The owner decided where a command runs: in the common queue, in order; a command sent during a turn
waits for the turn's end; messages are taken at once. The brief of the tech lead fixes the rest: the store's
conditional write of the link decides whose sign-in stands and `SignIns.one` goes; the start limit never reaches a
caller as `context.Canceled`.

One requirement of the first brief does not hold as it was worded (`design.md`, D-4): the message of a switch is
not delivered again by the platform. Telegram confirms updates by an offset, all up to it, so a later message
cannot be taken while an earlier one stays unconfirmed. What the owner observes is kept: the core that starts
answers the switch.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `start-signal`: where and when a command of the core runs, what a failure of a command does, what a restart
  leaves of a command, the port `command.Command`.
- `engine-command`: how a switch the core's end cut short is answered, what the capability stores, the port.
- `architecture`: the events of a command in the journal, the parts of the application.
- `connector-sign-in`: whose sign-in of a connector stands, what `manager.SignIns` holds, what the start limit
  bounds.
- `external-connectors`: the port `connectors.Store`.

## Requirements of open changes this change builds on

`signin-kept`, `sign-in-return`, `audit-faults`, `connector-error-kinds` and `send-outcome` (merged, not archived)
are archived before this change. The code this change is written on is `master` with all of them implemented.

| Capability | Requirement | Latest text in |
|---|---|---|
| `connector-sign-in` | `A sign-in that began is kept by the store of connectors` | `signin-kept` (ADDED) |
| `connector-sign-in` | `The sign-ins under way are held by the manager alone` | `signin-kept` (MODIFIED) |
| `external-connectors` | `The port connectors.Store` | `signin-kept` (MODIFIED) |

Every other requirement is written from `openspec/specs/`. `local-connectors`, which is not implemented, modifies
`The port connectors.Store` too: it is written again on this change's text when it is taken up.

## What is stored

- Two types of event in the table `events`, behind the port `journal`, appended by the ledger, for every command of
  the core and every press on a choice of one:
  - `command.received`, with the origin `<channel>:<message id>` and the data `{"channel", "address", "command"}`:
    the channel and the address its reply goes to, and the name of the command. It exists because the journal's
    order is the one queue of the core: the runner reaches the command where the owner sent it, between the turns;
    and because its origin makes a message delivered twice a repeat.
  - `command.ended`, with the data `{"id"}`, the origin of its `command.received`: the command returned, or was
    told as not finished. It exists because the journal is never changed: without it the runner would reach the
    command again at every start.
  Both have no turn. Neither holds a word of the call, and the model is given nothing of them.
- The words of a call are held in the memory of the core alone, under the call's identifier, from the handing over
  until the runner takes the call.
- `connectors.sign_in` is the column it was; the write of a link into it becomes conditional.
- Nothing else. No table, no column, no secret, no variable.

## What is deliberately absent

- The words of a command anywhere but in memory. A command the core's end cut short therefore cannot be run by the
  next core: it is told as not finished, and the owner sends it again. Nothing is run twice.
- A second attempt of a switch by the next core.
- A goroutine, a line or a queue of the commands beside the runner. A command sent during a turn waits for it, and
  a turn waits for a command that runs.
- A way for a command to pass a turn: `/engine` sent while a turn's model call does not return waits for the
  engine's own bound of a call.
- A reply of a command sent again. A reply the channel did not take is logged, and the command is ended.
- A bound on the calls in memory, a timeout of a command of the agent's own, a cancellation of a command by the
  owner. A command is bounded by what it calls, as today.
- A check in `Run` of whether the context has ended when a part returns `context.Canceled`.
- A place per connector taken in a `select`, in place of `SignIns.one`: the claim would still live in the process.
- A cause of the start limit's cancellation (`context.WithCancelCause`). A port returns `ctx.Err()`, not the cause.
- A bound of its own on the store's write of a sign-in's link. It runs within the time of the sign-in.

## Impact

Code: `internal/command` (`Resumer`), `internal/command/enginecommand`, `internal/agent` (`intake.go`,
`command.go`, `turns.go`, `ledger.go`, `events.go`), `internal/connectors` (`Store.SetSignIn`),
`internal/connectors/postgres`, `internal/connectors/connectorstest` (the store in memory, the contract suite),
`internal/connectors/manager` (`signin.go`, `manager.go`).
Configuration: none. Dependencies: none. Migrations: none. Documents: `AGENTS.md` (the rows of `internal/command`,
`internal/agent` and `internal/connectors/manager`).
