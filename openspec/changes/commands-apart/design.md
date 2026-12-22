## Context

**The reception.** `Agent.Run` starts one part per channel: `ch.Receive(work, accept)`. `Receive` hands every inbound
message to `accept` and confirms it to the platform only after `accept` returned nil; an error of `accept` ends
`Receive` with that error (`channel.Channel`). The Telegram adapter confirms by the offset of its next long poll, and
calls `accept` in the loop of that poll (`receive.go`).

`intake.accept` does three things for the owner. A message of text and a press on an approval card are appended to
the journal (`ledger.put`) and the runner is woken: the reception returns at once. A command of the core and a press
on a choice are run in place (`runCommand`): `c.Run` is called in the goroutine of `Receive`, and its error, wrapped
with the message and the command, is returned as the error of `accept`.

**The runner.** One goroutine, `Agent.run`, is the one reader of the journal's order: `turns.advance` takes the
first open turn of the fold, runs it or delivers its answer, and goes on until none is left or an answer did not
arrive; then the runner waits for a wake-up.

**What rests on the reception.** `Run` wraps each part once: an error that is `context.Canceled` is the core's stop
and no error of `Run` (`send-outcome`, D-5). That rule is right for a runner and receptions that end with
`context.Canceled` only when the core's context ended. It is wrong only because a command's error is returned as
the reception's. The engine command uses the same path on purpose: when the core stops during a switch it returns
the context's error, the message stays unconfirmed, the platform delivers it again to the core that starts on the
new engine, and that core answers `/engine <name>` with `Engine: <name>`.

**The sign-ins.** `Manager.begin` takes `SignIns.one`, reads the connector's row, starts the wait and holds the
mutex until the wait's first answer, for every connector. `exchange` bounds the time before a link by
`context.AfterFunc(start, cancel)`, where `cancel` ends `signing`, the context the store's write of the link is
called in. `SignIns.stops` keeps, by name, what ends the last wait, and `replace` ends that wait when the next
begins.

## Structure

No package, table, column, variable, process, goroutine or library is added. Two types of event are added to the
journal.

| Name | What changes | Decision |
|---|---|---|
| `command.Resumer` | New optional interface of a command: `Resume`, which answers a call the core's end cut short | D-4 |
| `command.Command` | An error of `Run` is the command's failure, told and logged; it no longer leaves the message unaccepted | D-3 |
| `command.Call` | Unchanged | |
| `enginecommand.Command` | Implements `Resumer` by its menu; returns nil when the core stopped during a switch | D-4 |
| `agent.intake` (`intake.go`) | `accept` appends the command's event with its words kept in memory, and returns; it runs nothing | D-1 |
| `agent.ledger` (`ledger.go`) | Appends `command.received` with the call's words kept under one lock, gives the runner the words of a call once, appends `command.ended` | D-1, D-2 |
| `agent` events (`events.go`) | `command.received`, `command.ended`, their stored forms, and their fold into the open commands of the state; `next` is the first open turn or command | D-2 |
| `agent.turns.advance` (`turns.go`) | Runs an open command where it stands in the order | D-2 |
| `agent` (`command.go`) | The run of one command by the runner, its failure, its end, and what a restart leaves of it; `reply` and `send` stay | D-2, D-3, D-4 |
| `agent.Agent.Run` (`agent.go`) | Unchanged: the runner and the receptions are its parts | D-5 |
| `connectors.Store.SetSignIn` | With a link: keeps it unless the row holds one, and returns the link the row holds | D-6 |
| `connectorstest`, `connectors/postgres` | The same, in memory and in one statement; the contract suite gets the case | D-6 |
| `manager.SignIns` | `one` and `replace` go; holds each wait under way and what ends it; a wait takes itself out | D-6, D-7 |
| `manager.begin`, `signIn`, `exchange` | No mutex; the end "another sign-in stands"; the start limit is stopped before the store is written | D-6, D-8 |

`internal/agent` imports what it imported. `internal/command` imports the standard library only. The import rules of
`.golangci.yaml` are unchanged.

Read for this design: `getUpdates` of the Bot API, <https://core.telegram.org/bots/api#getupdates> ("An update is
considered confirmed as soon as getUpdates is called with an offset higher than its update_id"; a call with the
offset of an unconfirmed update returns it at once); `context.AfterFunc` and its `stop`,
<https://pkg.go.dev/context#AfterFunc> (`stop` reports whether it stopped the function from being run);
`UPDATE ... RETURNING` of PostgreSQL, <https://www.postgresql.org/docs/current/sql-update.html>.

## Decisions

- **D-1 The reception appends the command's event and returns.** `intake.accept` decides as today who sent the
  message and what it is. For a command of the core, and for a press on a choice of one, it asks the ledger to take
  the call: the ledger appends `command.received` with the origin `<channel>:<message id>`, the channel, the
  address and the command's name, keeps the words of the call in a map in memory under that origin, and wakes the
  runner. The append and the keeping are done under one lock, which the runner's taking of the words shares, so the
  runner never finds an event of this core without its words. An origin the journal holds is a repeat, as for an
  input: nothing is appended, nothing is kept, nobody is woken, and `accept` returns nil. An error of the journal is
  the error of `accept`, as for an input.

  The words are in memory only. Of a press on a choice they are its one argument.

- **D-2 The runner runs a command where it stands in the journal's order.** The fold keeps the commands that have
  no end beside the open turns, and `next` returns the one of them, turn or command, with the lowest `seq`.
  `advance` runs a command as it runs a turn: when it is the first. It takes the words of the call from the
  ledger, which gives them once, calls `Run` of the command in the runner's context, and appends `command.ended`.

  So the order "commands answer in the order they were sent" holds by the journal: one reader, one order, for
  messages, presses on approval cards and commands alike. A command sent during a turn runs after the turn has
  finished, its answer has arrived and its approval cards are shown; a message sent while a command runs is
  appended at once and answered after the command. A command stands behind an open turn before it exactly as
  a later turn does; this change adds no rule of its own for it.

  A command is no input: it has no turn. It closes no approval (only a message of the owner does, in the step of
  its turn, `closeUnanswered`), starts no draft (a draft is started by the step of a turn) and adds nothing to the
  context of the model. An approval card pending when a command comes stays pending, and its press is taken as
  before.

- **D-3 A command's error ends with the command.** When `Run` returns an error, the runner logs the error
  `command failed` with `request_id` (the call's origin), `command` and `error`, replies
  `/<name> failed: <error>` to the call's address, appends `command.ended`, and goes on. It asks nothing of what
  the error is: `context.Canceled` of a context of the command's own is a failure as any other. A reply that the
  channel did not take is logged, as today, and not sent again. The runner itself ends as before: with the error
  of its context, or with an error of the journal.

  At the core's stop the command that runs has its context ended and returns what it returns. The append of its
  end is made in the ended context, in which the journal appends nothing and returns the context's error
  (`journal.Journal`): the runner ends with it, which is the stop, and the command keeps no end, with no question
  asked of the context.

- **D-4 What a restart leaves of a command.** A core that starts folds the journal and finds every command without
  an end; its memory holds no call. When the runner reaches such a command, in its order, the ledger has no words
  for it. The runner then does not run it. If the command offers `command.Resumer`, it calls `Resume` with the
  call's identifier, no words, and the reply to the address of the event. Otherwise it replies
  `/<name> was not finished: Duq restarted. Send it again.` Either way it appends `command.ended`. A command the
  core no longer has is told by the same text. An event that names a channel the core does not run is the
  runner's error, as it is for a turn. An error of `Resume` is treated as an error of `Run` (D-3).

  `Resume` is the one addition to the port. It exists for the switch of the engine. Today the platform keeps the
  message of a switch, unconfirmed, and delivers it to the core that starts. That cannot go on: Telegram confirms
  by offset, every update up to it, so the reception cannot take the message after `/engine claude` and leave
  `/engine claude` unconfirmed; a poll that names the offset of an unconfirmed update returns at once, so holding
  the offset back is a loop without a wait. The journal now keeps what the platform kept, for every command, and
  the engine command says what the answer to its cut call is: the engine the core runs on, with the choices of the
  others, its answer to `/engine` without a name.

  The engine command, for a switch to another engine, tells `Switching the engine to <name>.` and asks the node.
  When the node answered, it tells why the engine was not switched and returns nil. When the core's context ended
  meanwhile it tells nothing and returns nil; the runner's append of the end fails by the stop (D-3), and the core
  that starts resumes the call.

  *Rejected:* a field of `Call` that every command reads. Three commands of the connectors would each word the same
  refusal. *Rejected:* running `Run` with no words. `/connect` without words searches, `/key` answers its usage:
  neither says that the command was cut short. *Rejected:* `Call.Keep`, by which a command asked for its call to be
  kept: the runner keeps every call.

- **D-5 The rule of `Run` is unchanged.** Each part ends, when the core stops, with an error that is
  `context.Canceled`; `Run` returns nil for it and returns every other error. No part returns an error of a
  command, so the promise the rule rests on, that only the core's stop gives a part `context.Canceled`, holds.

- **D-6 The store's write of the link decides whose sign-in stands.** `Store.SetSignIn(ctx, name, link)` returns
  the link the row holds after it. With a link, it keeps the link only when the row holds none; with the empty
  link, it keeps that there is none, as today. In Postgres it is one statement,
  `UPDATE connectors SET sign_in = CASE WHEN $2 = '' OR sign_in = '' THEN $2 ELSE sign_in END WHERE name = $1
  RETURNING sign_in`; no row is `ErrNotFound` as today.

  `begin` takes no mutex. It reads the row: a row with a link answers with it, as today. Otherwise it starts a wait
  and waits for its first answer or the end of its request. In `ready` of `Return.Await` the wait keeps the
  connector, when it was not kept, and writes its link. When the link returned is its own, it goes on as today.
  When it is another, a sign-in begun at the same time stands: the wait answers its request with the text of the
  link that stands, ends its own exchange, and ends as "another sign-in stands": it writes nothing, removes
  nothing, and tells nothing more. Two requests for one server get one link, the one the store kept first; two
  requests for two servers do not meet. The commands run one at a time (D-2), but the model's tools connect beside
  them, so two requests still meet.

  *Rejected:* a place per connector's name taken in a `select` with the request's context (the audit's fix). The
  claim "a sign-in of this connector is beginning" would still live in the process beside the store.

- **D-7 `SignIns` holds the waits under way.** By the connector's name it holds, for each wait under way, what ends
  it and returns once it ended. A wait takes its entry out when it ends. A removal ends every wait of the name and
  returns once they ended, before it deletes (`signin-kept`, D-6, which `A removed connector keeps no token`
  needs); a connection that fails ends none (`connector-error-kinds`). The beginning of a sign-in ends no other
  wait: a wait whose request left before its link goes on to its link, which the next request reads from the row,
  or to the start limit. `Remove` registers nothing for a name without a wait.

- **D-8 The start limit is stopped before the store is written.** The start limit bounds the time until the server
  gave the link. In `ready` the wait first stops the limit (`stop` of `context.AfterFunc`). When the limit had
  already ended the sign-in, the wait writes nothing and the sign-in ends as `its sign-in did not start in time`.
  When the limit was stopped, the store is written in the sign-in's context, which the limit can no longer end: the
  write is bounded by the time of the sign-in, `DUQ_CONNECTORS_SIGNIN_TIMEOUT`, and by the end of the wait. The
  only cancellation left inside a sign-in is the end of its wait, by the core's stop or by a removal, which
  `signIn` already tells as `its sign-in was stopped`.

  This is "not sharing the limited context with the store calls" of the brief, not the cause. A port returns
  `ctx.Err()`, never the cause (`send-outcome`, D-5), so the cause would have to be read back from the context
  after the store returned `context.Canceled`: a decision by the moment. Here the store is never called in a
  context the limit ends, and nothing is asked afterwards. It is also what `connector-sign-in` already says: the
  bounds of a sign-in cover what is asked of the server, and what Duq keeps runs outside them.

## Alternatives

- **A line of the commands in memory and a goroutine beside the runner.** Refused by the owner: the commands stand
  in the common queue.
- **A table of calls with their words**, so that the next core runs a cut command again. Refused: the key of
  `/key` would be at rest in plain text outside the sealed store of secrets, and a table, a port and an adapter
  would be added. Nothing is run twice instead.
- **The words of a command in its event.** Refused: no word of a command enters the journal.
- **A command as an `input.received` of a kind of its own.** Refused: an input is a turn, with a step, an answer
  and its delivery; a command has none of them, and every rule of a turn would need its exception.

## Risks

- [A command the core's stop cut short, or that stood behind it, is not run] → the next core tells
  `/<name> was not finished: Duq restarted. Send it again.` A deployment restarts the core, so this is the moment
  of every deployment. A command that had done part of its work before the stop is told by the same text.
- [A turn that takes long holds every command, `/engine` included] → until the turn ends, at the latest by the
  engine's bound of a call. A command that takes long, a connection up to `DUQ_CONNECTORS_TIMEOUT` or a switch,
  holds the turns behind it.
- [A core restarted during a switch for another reason, before the node switched] → it answers
  `Engine: <the engine it still runs on>` with the choices; if the node switches after it, the core that then
  starts says nothing of the switch, since the command was ended.
- [A core killed between the reply of a command and its `command.ended`] → the next core tells the command as not
  finished though it was.
- [A reply of `/<name> failed:` carries the text of an error of Duq's own store] → as `Turn failed:` does.
- [Two sign-ins of one server begun at once both ask the authorization server] → one link is kept and given to
  both; the other exchange is ended.
- [A store that does not answer holds the write of a link up to `DUQ_CONNECTORS_SIGNIN_TIMEOUT`] → the request that
  began the sign-in ends with its own context before that.

## Migration Plan

No migration. A journal written before this change holds no event of a command. A rollback to the version before
does not start on a journal that holds `command.received`, an event of no turn it knows: roll forward.
