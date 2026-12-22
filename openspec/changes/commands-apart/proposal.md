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
- **F195, F197.** Because a command held the reception, at most one sign-in could begin at a time, and a mutex of
  the process, `SignIns.one`, held over the network exchange of every sign-in, stood in for a fact of the store.
  Once commands run apart from the reception that mutex would hold up every other connection, and its `Lock` does
  not end with the request. `SignIns.stops` keeps an entry for every connector ever signed in to or removed.

The audit's repair of F194 in `Run` (an error is the stop when it is `context.Canceled` and the context has ended)
is not taken: it is the decision by the moment that `send-outcome` removed (its D-5). With the origin removed, no
error of a command reaches `Run` as the reception's, and the rule of `Run` stays as it is.

## What Changes

- **The reception takes and returns.** A command of the core and a press on a choice are put into the line of the
  commands, in memory, and the handing over returns: the message is confirmed to the platform. A message and a
  press on an approval card sent while a command runs are appended to the journal at once.
- **One part of the application runs the commands**, one at a time, in the order they were handed over, beside the
  runner of the turns. It ends with the core's stop, which ends the command it runs.
- **A command's failure is its own.** An error of `Run` is logged with its message and its command and told to the
  owner as `/<name> failed: <error>`; the next command runs. It ends neither the reception nor the core, whatever
  error it is.
- **A call a command keeps is answered by the core that starts next.** The port gets `Call.Keep`: the journal holds
  that the call is under way (`command.kept`: its identifier, channel, address and command, never a word of it)
  until the command returned (`command.ended`). A core that starts runs every kept call that has no end, first,
  with no words. The engine command keeps the call of a switch before it asks the node.
- **BREAKING** (what the owner observes): after a switch, `Engine: <name>` of the new core carries the buttons of
  the other engines, as the answer to `/engine` does. A core that was restarted during a switch without being
  switched answers `Engine: <the engine it still runs on>` with its buttons; before, it tried the switch again.
- **BREAKING** (what the owner observes): a command other than a switch that the core's stop cut short, or that
  waited behind it, is not run by the next core; the log names it. Before, the platform delivered its message
  again.
- **BREAKING** for the port `command.Command`: `Call` gets `Keep`; an error of `Run` no longer leaves the message
  unaccepted.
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

The brief of the tech lead fixes the three decisions: a command leaves the reception; the store's conditional write
of the link decides whose sign-in stands and `SignIns.one` goes; the start limit never reaches a caller as
`context.Canceled`. `design.md` presents two mechanisms for the first and recommends one; what the recommended one
changes for the owner is the three lines marked BREAKING above.

One requirement of the brief does not hold as it was worded, and is held in another form (`design.md`, D-4): the
message of a switch is not delivered again by the platform. Telegram confirms updates by an offset, all up to it,
so a later message cannot be taken while an earlier one stays unconfirmed. What the owner observes is kept: the
core that starts answers the switch.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `start-signal`: where a command of the core runs, the order of the commands, what a failure of a command does,
  the port `command.Command` and the values of a call.
- `engine-command`: how a switch the core's end cut short is answered, what the capability stores, the port.
- `architecture`: the parts of the application, and the events of the journal that belong to no turn.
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

- Two types of event in the table `events`, behind the port `journal`, appended by the ledger:
  - `command.kept`, with the data `{"id", "channel", "address", "command"}`: the identifier of the call
    (`<channel>:<message id>`), the channel and the address its reply goes to, and the name of the command. It
    exists because a call that ends the core, a switch of the engine, is owed an answer that only the next core can
    give, and nothing else outlives the core: the platform no longer holds the message, since the reception
    confirmed it.
  - `command.ended`, with the data `{"id"}`: the command of that call returned. It exists because the journal is
    never changed: without it every start would answer the call again.
  Both have no turn and no origin. Neither holds a word of the call.
- The words of a call are held in the memory of the core alone, from the handing over until the command returned.
- `connectors.sign_in` is the column it was; the write of a link into it becomes conditional.
- Nothing else. No table, no column, no secret, no variable.

## What is deliberately absent

- A table of calls, and the run of every command again after a restart. A command taken and not ended when the
  core stops is not run by the next core, unless the command kept its call. Its words lived in memory only, so
  nothing can run it again; the log names it and the owner sends it again. `design.md` presents the table as the
  second mechanism, with what it costs.
- The words of a kept call in the journal. A kept call is run again without words: the engine command then shows
  the engine the core runs on, which is the answer a switch is owed.
- A second attempt of a switch by the next core.
- A bound on the line of the commands, a timeout of a command of the agent's own, a retry of a command, a
  cancellation of a command by the owner. A command is bounded by what it calls, as today.
- Commands run at once, each in a goroutine of its own. They would answer out of order.
- A command as an input of the journal in the runner's order. Its words would enter the journal, and `/engine`
  would wait behind a running turn.
- A check in `Run` of whether the context has ended when a part returns `context.Canceled`.
- A check at the reception that a command's message was taken before. A message the platform delivers twice, a
  core killed between the handing over and the next poll, runs its command twice, as today.
- A place per connector taken in a `select`, in place of `SignIns.one`: the claim would still live in the process.
- A cause of the start limit's cancellation (`context.WithCancelCause`). A port returns `ctx.Err()`, not the cause.
- A bound of its own on the store's write of a sign-in's link. It runs within the time of the sign-in.

## Impact

Code: `internal/command` (`Call.Keep`), `internal/command/enginecommand`, `internal/command/commandtest`,
`internal/agent` (`intake.go`, `command.go`, `agent.go`, `ledger.go`, `events.go`), `internal/connectors`
(`Store.SetSignIn`), `internal/connectors/postgres`, `internal/connectors/connectorstest` (the store in memory, the
contract suite), `internal/connectors/manager` (`signin.go`, `manager.go`).
Configuration: none. Dependencies: none. Migrations: none. Documents: `AGENTS.md` (the rows of `internal/command`,
`internal/agent` and `internal/connectors/manager`).
