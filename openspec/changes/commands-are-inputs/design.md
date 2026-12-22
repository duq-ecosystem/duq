## Context

**The turn.** An `input.received` opens a turn. The fold (`events.go`) keeps the open turns in `state.open`, in the
order of the journal. The runner (`turns.advance`) takes the first: a turn without `turn.finished` is stepped
(`turns.step`), a finished one is delivered (`turns.deliver`), which closes it with `answer.delivered`,
`answer.undelivered` or `answer.withheld`. What differs between the kinds of an input is decided by the kind: what
the step does before the model call, what the model is given of the input (`state.start`), what the owner is sent
(`turn.text`).

**The command today.** `intake.accept` appends `command.received`, with no word of the call, and keeps the words in
`ledger.calls`. The fold keeps a second list, `state.commands`, and `state.command` orders it against `state.open`.
`advance` runs the command (`commands.run`), which takes the words from the ledger once and appends
`command.ended`. A core that starts has no words: it calls `Resume` of a `command.Resumer` or tells the fixed text.

**The key.** `Manager.Key` reads the connector and its kept keys, writes the key as the value of the first header
that waits for one into the secret `connector/<name>`, and goes on with the connection (`finish`): the network
exchange with the server, bounded by `DUQ_CONNECTORS_TIMEOUT`.

**The switch.** `enginecommand` sends `Switching the engine to <name>.` and asks the node for every name
(`switch-owned-by-node`). The node's `duq switch` recreates the core; the core that starts answers the call by
`Resume`. A node opens its tunnel to the core after the core is up, with the pause of gRPC's backoff.

## Structure

No package, table, column, variable, process, goroutine, lock or library is added. One kind of input is added to
the journal, and two types of event are no longer appended.

| Name | What changes | Decision |
|---|---|---|
| `agent` kinds (`events.go`) | `kindCommand`; `inputData.Words` | D-1 |
| `agent.intake` (`intake.go`) | A command is put as an input of the kind `command`, after its `Keeper`, if any, was given the words | D-1, D-3 |
| `agent.ledger` (`ledger.go`) | `put` is the one way an input enters; `mu`, `calls`, `call`, `words`, `end`, `receive` go | D-1 |
| `agent` fold (`events.go`) | `state.commands`, `state.command`, `call`, `commandData`, `endedData` go; `command.received` and `command.ended` are passed; a turn of a command puts nothing into the context and sends no answer | D-2, D-6, D-7 |
| `agent.turns` (`turns.go`) | `advance` takes the first open turn only; `run` gives a turn of a command to `commands.run` and any other to `step` | D-2 |
| `agent.commands` (`command.go`) | `run` runs the command of a turn and ends the turn; `answer` goes | D-2, D-5 |
| `command.Keeper` | New optional interface of a command: `Keep` | D-3 |
| `command.Resumer` | Removed | D-4 |
| `enginecommand.Command` | `Resume` goes; `Run` answers the engine the core runs on with the menu, without the node | D-4 |
| `nodes.ErrNotConnected` | Its text, in words of the owner | D-4 |
| `manager` (`command.go`, `manager.go`) | The command `key` offers `Keeper`; `Manager.Key` goes: its first half is the keeping, its second the run | D-3 |

`internal/agent` and `internal/command` import what they imported. The import rules of `.golangci.yaml` are
unchanged.

## Decisions

- **D-1 A command is put as an input.** `intake.accept` decides, as today, who sent the message and what it is. For
  a command of the core, and for a press on a choice of one, it calls `ledger.put` with the origin
  `<channel>:<message id>` and the data `kind` `command`, `channel`, `address`, `user`, `command` (the name) and
  `words`. An origin the journal holds is a repeat; an error of the journal is the error of `accept`; the runner is
  woken: all as for a message, by the same function.

- **D-2 The turn of a command runs the command.** `advance` has one question again: the first open turn. A turn
  that is not finished is run by `turns.run`: a turn of the kind `command` by `commands.run`, any other by `step`.
  So a command closes no approval (only the step of a message does), starts no draft and calls no engine.
  `commands.run`:

  1. finds the channel of the input and the command; a channel the core does not run is the runner's error, as
     for an answer, and so is a command it does not have (D-5);
  2. calls `Run` of the command in the runner's context, with the call's identifier (the origin), the words of the
     input, and the reply to the address of the input;
  3. on an error of `Run`, logs `command failed` and replies `/<name> failed: <error>`, as today;
  4. appends `turn.started` and `turn.finished`, without an error, in one append (`ledger.start`), as a press on
     an approval that is no longer pending ends its turn.

  `advance` then finds the turn finished and delivers it. `turn.text` says that a turn of a command sends nothing,
  as it says of a press on an approval that is no longer pending; `deliverAnswer` appends `answer.withheld`, and the
  turn is closed. No event is appended that a turn does not already have.

  An error of a command is not the turn's failure (`turn.finished` with an error): that would end the engine
  session and tell the model of a failed turn, which a command is not to the model.

  At the core's stop the command that runs has its context ended and returns what it returns. The append is made
  in the ended context, in which the journal appends nothing and returns the context's error: the runner ends
  with it, which is the stop, and the turn stays as it was received. It is not a started turn without an end, so
  the next start keeps the engine session.

- **D-3 A command that takes a secret keeps it before the journal is given the call.** `command.Keeper` is an
  optional interface of a command with one method, `Keep(ctx, words)`, which returns the words the journal keeps.
  `intake` calls it, when the command of the call offers it, before `ledger.put`, and puts the words it returned.
  An error of `Keep` is the error of `accept`: nothing is appended, the message is not confirmed, and the reception
  ends, as on an error of the journal.

  The command `key` is the one `Keeper`. Its `Keep`, for the words `<name> <key>`, reads the connector and its kept
  keys, and when a header waits for a key writes the key as that header's value into the secret `connector/<name>`:
  the first half of today's `Manager.Key`, calls of Duq's own stores only. It returns

  - no word, for a call that is not two words: the journal is given nothing a key may be in;
  - the server's name, when no such connector is kept or none of its headers waits;
  - the server's name and the identity of the connector (`Connector.ID`), when one of its headers waited: the key
    was written for that identity (`put`), which writes nothing for a connector that is gone.

  Its `Run` reads the form back: no word, or more than two, is the usage; one word is `Nothing asks for a key.`;
  two words go on with the connection (`finish`) of the connector the store keeps under the name, when it is the one
  of the journaled identity, and answer `No MCP server is connected as <name>.` otherwise: the second half of
  today's `Manager.Key`. Every text the owner is sent stays what it is.

  `Keep` reaches no server and has no context of its own. What it reads and writes is what `Manager.Key` reads and
  writes today, in the same secret, behind the same port.

  *Rejected:* the key in a secret named by the call, written by the reception and read and deleted by the run. It
  keeps the journal's order for the whole of `/key`, and adds a kind of secret, a deletion, a secret left by a core
  that ended between the run and the deletion, and the port `secrets` to the application. *Rejected:* a method that
  only cuts the secret out of the words, with the reception writing it: the application would know where a
  connector's key is kept. *Rejected:* `Keep` declared in the application and not in the port: a method of the
  manager that no port names.

- **D-4 The core answers for the engine it runs on, and a command is run again as it was run.** The engine command
  is given the engine the core was started with. For `/engine <name>` with that name it answers the menu,
  `Engine: <name>` with the choices of the others, and does not ask the node; for another name it sends
  `Switching the engine to <name>.` and asks the node. A switch that succeeded ends the core: a core that still
  runs after the node answered without an error is told as `the stack was not started again`.

  So the call of a switch needs nothing of its own after a restart. The core that starts runs the open turn of
  `/engine <name>` again, runs on `<name>`, and answers the menu, in the channel and at the address of the call,
  without the node, whose tunnel is opened only after the core is up.

  `switch-owned-by-node` (D-1) asked the node for every name so that `/engine <the engine Duq runs on>` would
  repair an installation whose `.env` a failed start left on another engine. The owner refused what that costs:
  the engine that already runs was refused when no node was connected. An installation left so is repaired by
  `/engine <the other engine>` and back, or by `duq switch` on the server.

  A node that is not connected is told in the text of `nodes.ErrNotConnected`, the one place of that sentence:
  `the program on the server that switches the engine is not connected`.

  The commands of the connectors are run again as they are: `/connect` goes on with what is kept, `/key` goes on
  with the connection, `/connectors` lists, refreshes, sets or removes again. A removal that was finished before
  the stop answers `No MCP server is connected as <name>.`

  *Rejected:* `Call.Again`, a mark of a call a core that ended began, read by the engine command: `command.Resumer`
  as one bit, with `turn.started` appended before the command to carry it. *Rejected:* keeping `command.Resumer`.

- **D-5 A command the core does not have is the runner's error.** A turn of the kind `command` whose command is not
  among `Parts.Commands` was appended by a version that had it. `commands.run` returns an error that names the
  turn and the command, as it does for a channel the core does not run. No text is made up for it.

- **D-6 The events of a command of a journal written before change nothing.** `state.apply` passes
  `command.received` and `command.ended` as it passes `owner.greeted`: they open nothing, close nothing, and the
  model is given nothing of them. They are the history of commands that ended. A `command.received` without its
  `command.ended` is a command the last core of `commands-apart` did not end: this version does not run it (its
  words were never kept) and tells nothing of it. No row is migrated: the journal is never changed, and nothing
  reads those rows.

- **D-7 The model is given nothing of a command, decided in one place.** The context of the model holds what
  `state.start` puts into it when a turn is started. For a turn of the kind `command` it puts nothing. A turn of a
  command has no `model.replied` and no failure, so the fold puts nothing else of it: `state.messages`,
  `state.request` and the compaction read `state.context` and are unchanged.

## Alternatives

- **Keep `commands-apart` and move only the words into a sealed table.** Refused: it keeps the second family of
  events, the second list and the second order, and adds a table.
- **Seal the words in the event with `DUQ_STORE_KEY`.** Refused: a second place of secrets, outside the port
  `secrets`.
- **A command's failure as the turn's failure**, sent as the turn's answer. Refused in D-2.
- **`answer.withheld` appended by the command's step too.** Refused: a second place would close a turn.

## Risks

- [The key is kept by what the store holds when the message arrives] → `/key` sent while the `/connect` that makes
  the server wait still stands in the queue keeps nothing and is answered `Nothing asks for a key.` when the runner
  reaches it; the owner sends the key again after Duq asked for it.
  Two keys of one server sent at once are both kept before the first command runs: the first answers with the
  connection and the second `<title> is already connected.`
- [The reception keeps a key while the runner or the end of a sign-in removes the connector] → the write and the
  removal take the vault's one place and the write names the connector by its identity (`connector-identified`):
  nothing is written for a connector that is gone, and the command answers that the server is not connected.
- [A `/key` message delivered twice, when the core ended between the keeping and the platform's confirmation] →
  the second keeping finds the first header filled: for a server with one such header the call is answered
  `Nothing asks for a key.` and `/connect <name>` goes on; for a server with several the key is kept as the next
  header's too, and the owner removes the server and connects it again. Before `commands-apart` the same held.
- [A store failure while the key is kept] → the core ends with the store's error, and the platform delivers the
  message again to the core that starts.
- [A command that had done part of its work before the stop is run again] → as a turn is. What a second run
  answers is in D-4.
- [A core restarted during a switch for another reason, before the node switched] → the core that starts runs
  the call again: it sends `Switching the engine to <name>.` a second time and asks the node, which is refused as
  not connected when its tunnel is not open yet. The owner asks again.
- [An installation whose `.env` a failed start left on another engine than the core runs on] → `/engine <the
  engine Duq runs on>` no longer repairs it (D-4).
- [The text of `nodes.ErrNotConnected` names the switch] → the switch is what the core asks of a node today besides
  its version; a second request of the port words the sentence again.
- [A command of the journal that a later version does not have] → the core does not serve until a version that has
  it runs (D-5).
- [A command received and not ended by the last core of `commands-apart`] → not answered (D-6). It is the command
  that stood in the queue when the deployment of this change stopped the core.
- [A turn that takes long holds every command, and a command that takes long the turns behind it] → as today.

## Migration Plan

No migration. A rollback to the version before does not start on a journal that holds an input of the kind
`command`: roll forward.
