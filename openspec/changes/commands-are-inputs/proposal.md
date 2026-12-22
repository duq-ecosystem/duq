## Why

`commands-apart` took the work of a command out of the channel's reception by adding a second mechanism beside the
turn: a second family of events (`command.received`, `command.ended`), a second list in the fold (`state.commands`)
with a rule that orders it against the open turns (`state.command`), a map of the words of the calls in the memory
of the core under a mutex (`ledger.calls`, `ledger.mu`, `ledger.call`, `ledger.words`, `ledger.end`), an optional
interface for what a restart leaves (`command.Resumer`), and a text for everything else
(`/<name> was not finished: Duq restarted. Send it again.`).

All of it has one origin: the rule "no word of a command enters the journal", made because one command, `/key`,
carries a secret. The rule keeps every word of every command out of the one place that survives a restart, so the
words live in process memory, which a restart loses: state that must survive a restart is kept in memory, against a
rule of this repository, and every deployment tells the owner to send the command again. The rule was drawn one
level too wide. The secret is one word of one command; the place of a secret is the store of secrets; everything
else of a command is as plain as a message.

The owner decided (22.12) that a command stands in the common queue with the messages and is run in order by the
runner. The queue is the journal's `input.received`. This change makes a command exactly that.

## What Changes

- **A command of the core is an input.** The reception appends `input.received` of the new kind `command`, with the
  command's name and its words, and returns. It opens a turn, as every input does. The runner reaches the turn in
  the one order of the open turns and runs the command where it would call the engine; the turn ends with the
  turn's own events. One family of events, one list, one order.
- **A secret never reaches the journal because its command keeps it first.** A command may offer `command.Keeper`:
  the reception gives it the words of the call before the journal is given anything, the command keeps the secret
  among them in the store of secrets, and returns the words the journal keeps. Only `/key` offers it: it keeps the
  key in the secret `connector/<name>`, where it is kept today, and gives the journal the server's name and the
  identity of the connector the key was kept for.
- **A command the core's end cut short is run again**, from the journal, by the core that starts, as a turn is.
  `/<name> was not finished: Duq restarted. Send it again.` goes.
- **BREAKING** (what the owner observes): a command sent before a restart, or cut short by one, is answered after
  it; before, the owner was told to send it again.
- **The engine Duq runs on is answered by the core.** `/engine <the engine Duq runs on>` is answered
  `Engine: <name>` with the choices of the others, without the node: which engine the core runs on, the core knows
  from its own configuration. The node is asked for a switch to another engine only. So the core that starts after
  a switch, which runs the call of the switch again, answers it: `command.Resumer` goes, and nothing takes its
  place.
- **BREAKING** (what the owner observes): `/engine <the engine Duq runs on>` no longer asks the node and is no
  longer refused when no node is connected (`switch-owned-by-node` asked it for every name); a switch to another
  engine with no node connected is told as
  `Engine not switched: the program on the server that switches the engine is not connected`, where it was
  `node not connected`.
- **BREAKING** for the port `command.Command`: `Resumer` is removed; `Keeper` is added.
- **BREAKING** (what the owner observes): a failure of Duq's own store while `/key` keeps the key ends the core, as
  a failure of the journal at the reception does; before, it was told as `/key failed: <error>`.
- **The model is given nothing of a command**, as today: the fold puts no message of a turn of the kind `command`
  into the context.
- **The events `command.received` and `command.ended` of a journal written before** are read and change nothing.
  No row is changed or deleted.

## Where the brief of the tech lead did not hold as worded

1. **"A cut command is simply run again" holds for a switch only with the owner's rule of 22.12.** With the node
   asked for every name (`switch-owned-by-node`), the core that starts after a switch would send
   `Switching the engine to <name>.` a second time and ask a node whose tunnel is not open yet. With the engine the
   core runs on answered by the core, the call run again is answered `Engine: <name>`, and no second run path is
   needed (`design.md`, D-4).
2. **Keeping the key at the reception is outside the journal's order.** The key is kept against what the store
   holds when the message arrives, not when the runner reaches the command, and by the goroutine of the reception,
   beside the runner (`design.md`, D-3 and Risks). Nothing is added to serialise it: the write of a secret and the
   removal of its connector already take one place, and a write names its connector by its identity
   (`connector-identified`).
3. **A `/key` message the platform delivers twice keeps its key twice.** The key is kept before the journal can say
   that the origin is a repeat; no transaction spans the two ports (`design.md`, Risks).

## Decisions for the lead

None stops the change. Three things the owner observes are named in `design.md` as its consequences and are the
owner's to overrule: a store failure at `/key` stops the core (D-3); a core restarted during a switch that did not
switch asks the node again (D-4); a command the core no longer has stops the runner with an error that names it
(D-5); a command without an end in a journal written by `commands-apart` is not
answered by the first core of this change (D-6).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `input-types`: the kind `command` of an input, and what its data holds.
- `start-signal`: where a command stands and runs, what the journal keeps of it, what a failure, a stop and a
  restart leave of it, what the capability stores.
- `engine-command`: when the node is asked, how a refusal is worded, how a switch the core's end cut short is
  answered, what the capability stores, the port.
- `architecture`: a command is a turn of the journal; the events of a command written before; what the journal
  stores.
- `external-connectors`: where and when `/key` keeps the key; the commands of the connectors are inputs.

## Requirements of open changes this change builds on

`commands-apart`, `switch-owned-by-node`, `connector-error-kinds` and `connector-identified` (merged, not archived)
are archived before
this change. The code this change is written on is `master` with all of them implemented.

| Capability | Requirement | Latest text in |
|---|---|---|
| `start-signal` | the seven requirements `commands-apart` added | `commands-apart` (ADDED) |
| `engine-command` | `A switch the core's end cut short is answered by the core that starts` | `commands-apart` (ADDED) |
| `engine-command` | `The engine command is the owner's and leaves no input`, `What engine-command stores`, `The port command.Command answers through a reply that cannot fail` | `commands-apart` (MODIFIED) |
| `architecture` | `The events of a command belong to no turn` | `commands-apart` (ADDED) |
| `architecture` | `What architecture stores`, `A command of the core is a value given to the application` | `commands-apart` (MODIFIED) |
| `external-connectors` | `The key is kept past the model` | `connector-error-kinds` (MODIFIED) |

`A switch is asked of the node` and `A switch that fails is told with its cause` of `engine-command`, whose
latest text is in `switch-owned-by-node`, are replaced. `client-interface`, which is not implemented, modifies
`The key is kept past the model` too: it is written again on this change's text when it is taken up.
`choices-one-message` replaces `The kinds of an input are one table of the agent` of `architecture` by a
requirement of the same text; this change adds a kind and changes neither.

## What is stored

- One row of the table `events` per command of the core and per press on a choice of one, behind the port
  `journal`, appended by the ledger: `input.received` with the origin `<channel>:<message id>` and the data
  - `kind`: `command`. It exists because the fold decides by the kind what a turn does.
  - `channel`, `address`: where the replies of the command go. They exist because the core that runs the command
    may be another than the one that received it.
  - `user`: the owner's identifier, as on every input of a person.
  - `command`: the name of the command. The field is the one a message's input keeps the messenger's command in.
  - `words`: the words of the call as the journal keeps them: the words after the command, of a press its
    argument, and of a command that offers `Keeper` the words it returned. It exists because a command the core's
    end cut short is run again by the next core, which has nothing but the journal.
- The events of the turn of a command, which are the events of every turn: `turn.started` and `turn.finished`,
  appended together when the command returned, and `answer.withheld`, which closes the turn: a command sends its
  replies itself, and its turn has no answer.
- Of `/key`, the `words` are: none for a call that is not `<name> <key>`; the server's name when nothing waited
  for a key; the server's name and the identity of its connector (`connectors.Connector.ID`) when a header
  waited. The key itself is in the secret
  `connector/<name>` of the table `secrets`, behind the port `secrets`, where it is today.
- Nothing else. No table, no column, no secret of a new kind, no variable, no migration.

## What is deliberately absent

- A word of a command in the memory of the core between the reception and the run.
- `command.received` and `command.ended` appended by this version. The rows a journal already holds stay and are
  read as history.
- A migration of data. An old event of a command changes nothing in the fold.
- A second list, a second order or a second run path of the commands.
- A text for a command a restart cut short.
- A staging place for a secret (a secret named by the call, read and deleted by the run): a second kind of secret
  with a lifetime of its own.
- A lock of its own between the reception's keeping of a key and the runner.
- A check of whether the journal holds the origin before the key is kept: the port `journal` has no such question,
  and none is added.
- A reply of a command in the journal. A reply the channel did not take is logged and not sent again, as today.
- A mark of a call that is run again, on the port or in the journal. A command is run again as it was run.
- A question to the node of which engine the installation runs on.
- A way to run a command the core does not have.

## Deleted, by name

`command.Resumer`; `(*enginecommand.Command).Resume`; the text `node not connected`; `ledger.mu`, `ledger.calls`, `ledger.call`, `ledger.words`,
`ledger.end`, `ledger.receive` (it is `ledger.put` again); `state.commands`, `state.command`; the types `call`,
`commandData`, `endedData`; the typed events `commandReceived` and `commandEnded` (two names of the old types stay,
for the fold to pass them); `commands.answer`; `Manager.Key` (its two halves are the keeping and the run of the
command `key`); the text `/<name> was not finished: Duq restarted. Send it again.`

## Size

Lines of working code, without blank and comment lines, on `master` and after this change:

| File | Before | After |
|---|---|---|
| `internal/agent/ledger.go` | 98 | 73 |
| `internal/agent/events.go` | 384 | 358 |
| `internal/agent/command.go` | 62 | 57 |
| `internal/agent/turns.go` | 155 | 157 |
| `internal/agent/intake.go` | 62 | 70 |
| `internal/agent/agent.go` | 168 | 168 |
| `internal/command/command.go` | 23 | 23 |
| `internal/command/commandtest/command.go` | 37 | 37 |
| `internal/command/enginecommand/enginecommand.go` | 60 | 51 |
| `internal/connectors/manager/command.go` | 66 | 103 |
| `internal/connectors/manager/manager.go` | 416 | 397 |

`internal/agent` 929 to 883; `internal/command` with its packages 120 to 111; `internal/connectors/manager` 482 to
500: the one action `Key` is now the two halves of the command `key`, the keeping and the run, with the type that
offers `Keeper`. The sum is 1531 to 1494.

## Impact

Code: `internal/command` (`Keeper`, no `Resumer`), `internal/command/enginecommand`, `internal/nodes` (the text of
`ErrNotConnected`),
`internal/agent` (`intake.go`, `command.go`, `turns.go`, `ledger.go`, `events.go`, `agent.go`),
`internal/connectors/manager` (`command.go`, `manager.go`).
Configuration: none. Dependencies: none. Migrations: none. Documents: `AGENTS.md` (the rows of `internal/command`
and `internal/agent`).
