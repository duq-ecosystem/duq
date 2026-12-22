## Context

**The reception.** `Agent.Run` starts one part per channel: `ch.Receive(work, accept)`. `Receive` hands every inbound
message to `accept` and confirms it to the platform only after `accept` returned nil; an error of `accept` ends
`Receive` with that error (`channel.Channel`). The Telegram adapter confirms by the offset of its next long poll, and
calls `accept` in the loop of that poll (`receive.go`).

`intake.accept` does three things for the owner. A message of text and a press on an approval card are appended to
the journal (`ledger.put`) and the runner is woken: the reception returns at once. A command of the core and a press
on a choice are run in place (`runCommand`): `c.Run` is called in the goroutine of `Receive`, and its error, wrapped
with the message and the command, is returned as the error of `accept`.

**What rests on that.** `Run` wraps each part once: an error that is `context.Canceled` is the core's stop and no
error of `Run` (`send-outcome`, D-5). That rule is right for the parts as they are meant, a runner and receptions
that end with `context.Canceled` only when the core's context ended. It is wrong only because a command's error is
returned as the reception's. The engine command uses the same path on purpose: when the core stops during a switch
it returns the context's error, the message stays unconfirmed, the platform delivers it again to the core that
starts on the new engine, and that core answers `/engine <name>` with `Engine: <name>`.

**The sign-ins.** `Manager.begin` takes `SignIns.one`, reads the connector's row, starts the wait and holds the
mutex until the wait's first answer, for every connector. `exchange` bounds the time before a link by
`context.AfterFunc(start, cancel)`, where `cancel` ends `signing`, the context the store's write of the link is
called in. `SignIns.stops` keeps, by name, what ends the last wait, and `replace` ends that wait when the next
begins.

## Structure

No package, table, column, variable, process or library is added. Two types of event are added to the journal.

| Name | What changes | Decision |
|---|---|---|
| `command.Call` | Gets `Keep`, a function that keeps the call past the end of the core | D-4 |
| `command.Command` | An error of `Run` is the command's failure, told and logged; it no longer leaves the message unaccepted | D-3 |
| `commandtest.Command` | Records as before; nothing of `Keep` | D-4 |
| `enginecommand.Command` | Keeps the call of a switch before it asks the node; returns nil when the core stopped | D-4 |
| `agent.intake` (`intake.go`) | `accept` puts a call into the line and returns; it runs nothing | D-1 |
| `agent.commands` (`command.go`) | New part: the line of the calls and the one goroutine that runs them; `reply` and `send` stay in this file | D-1, D-2, D-3 |
| `agent.Agent.Run` (`agent.go`) | Starts the commands' part as it starts the runner and the receptions; the rule of the stop is unchanged | D-1, D-5 |
| `agent.Agent.Start` | Gives the commands' part the kept calls of the journal; refuses one whose command or channel the core does not have | D-4 |
| `agent.ledger` (`ledger.go`) | Appends `command.kept` and `command.ended`, as `put` appends: without reading the journal | D-4 |
| `agent` events (`events.go`) | `command.kept`, `command.ended`, their stored forms and their fold into the kept calls of the state | D-4 |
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

- **D-1 The reception puts a call into a line and returns.** `intake.accept` decides as today who sent the message
  and what it is. For a command of the core and for a press on a choice of a command it makes the call — the
  identifier, the words, the command, the channel and the address — hands it to the commands' part and returns nil.
  The handing over appends the call to a slice under a mutex and signals a channel of one place, as `ledger.put`
  wakes the runner: it never waits. The commands' part is one goroutine, started by `Run` as a part of its group:
  it takes the first call of the line, runs it, and waits for the signal or the end of its context when the line is
  empty.

  The line is a slice in memory, without a bound. It is needed by two requirements together: the reception returns
  at once, and the commands run one after another in the order they came, so a call that came while another runs
  has to be held somewhere. A channel with a buffer would stop the reception when the buffer is full. What it holds
  is the calls the owner sent and the core has not run yet.

- **D-2 One command at a time, in the order of the line.** The one goroutine runs one call to its end before it
  takes the next, so a reply of a later command never precedes a reply of an earlier one. A press on a choice is a
  call in the same line. The calls the journal kept (D-4) are in the line before the reception starts.

  The commands run beside the turns, not in their order: `/connectors` is answered while a turn runs, as today.

- **D-3 A command's error ends in the commands' part.** When `Run` of a command returns an error, the part logs the
  error `command failed` with `request_id` (the call's identifier), `command` and `error`, replies
  `/<name> failed: <error>` to the call's address, and takes the next call. It asks nothing of what the error is:
  `context.Canceled` of a context of the command's own is a failure as any other. The part itself ends in two ways
  only: with the error of its context, from its wait, and with an error of the journal (D-4), which is the core's
  failure as it is the runner's.

  At the core's stop the command that runs has its context ended and returns what it returns; when that is an
  error, it is logged as above, and its reply is a send in an ended context, which does not arrive and is logged as
  a reply not sent. The calls still in the line are each logged, the warning `command not run` with `request_id`
  and `command`, and dropped.

  *Rejected:* returning the command's error as the error of the part, so that the core ends and is started again.
  It is the defect F194 moved one goroutine over: `Run` would read a command's `context.Canceled` as the stop, and
  the part would end while the core lives. *Rejected:* logging only. The owner sent a command and would read
  nothing.

- **D-4 A call the core's end must not lose is kept by the journal, without its words.** Today the platform keeps
  the message of a switch: it stays unconfirmed. That cannot go on. Telegram confirms by offset, every update up to
  it, so the reception cannot take the message after `/engine claude` and leave `/engine claude` unconfirmed; a
  poll that names the offset of an unconfirmed update returns at once, so holding the offset back is a loop without
  a wait. A second `getUpdates` beside the first is refused by Telegram. So the fact "a switch asked by this
  message at this address is not answered yet" has to be kept by the core, and state that survives a restart is
  kept in Postgres, in one place.

  The port: `Call.Keep(ctx) error`. A command calls it before the work that may end the core. The ledger appends
  `command.kept` with the call's identifier, channel, address and command name. When `Run` of a kept call returned,
  with or without an error, the commands' part appends `command.ended` with the identifier. An append in a context
  that has ended appends nothing and returns the context's error (`journal.Journal`): a call the stop cut short
  keeps its `command.kept` without an end, with no question asked of the context. Both appends are made as
  `ledger.put` makes its own, without a read of the journal: the state is the runner's, and the kept calls are read
  from it once, in `Start`, before any goroutine runs.

  `Start`: after the journal is read, every kept call without an end is put into the line, in the order of the
  journal, with its identifier, no words, and its channel and address for the reply. A kept call whose command or
  channel the core does not have stops the start with an error that names it, as an input of an unknown kind does.
  The call is run as any other and ended after it.

  The engine command: for a switch to another engine it calls `Keep`, tells `Switching the engine to <name>.`, and
  asks the node. An error of `Keep` is the error of `Run`. When the node answered, it tells why the engine was not
  switched and returns nil: the call is ended. When the core's context ended meanwhile it tells nothing and returns
  nil: the end is not appended, and the core that starts runs `/engine` of that call without words, which answers
  `Engine: <the engine it runs on>` with the choices of the others. No other command keeps its call.

  This is the requirement "the message of an engine switch is delivered again to the new core and answered there"
  in the form that can hold: not the platform but the journal hands the call to the new core, and what it hands
  over has no words.

- **D-5 The rule of `Run` is unchanged.** Each part ends, when the core stops, with an error that is
  `context.Canceled`; `Run` returns nil for it and returns every other error. The commands' part is one more such
  part. No part returns an error of a command, so the promise the rule rests on, that only the core's stop gives a
  part `context.Canceled`, now holds for every part.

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
  requests for two servers do not meet.

  *Rejected:* a place per connector's name taken in a `select` with the request's context (the audit's fix). The
  claim "a sign-in of this connector is beginning" would still live in the process beside the store.

- **D-7 `SignIns` holds the waits under way.** By the connector's name it holds, for each wait under way, what ends
  it and returns once it ended. A wait takes its entry out when it ends. A removal ends every wait of the name and
  returns once they ended, before it deletes (`signin-kept`, D-6, which `A removed connector keeps no token`
  needs); a connection that fails ends none (`connector-error-kinds`). The beginning of a sign-in ends no other wait: a wait
  whose request left before its link goes on to its link, which the next request reads from the row, or to the
  start limit. `Remove` registers nothing for a name without a wait.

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

## The two mechanisms for a command

Both hold the five requirements of the brief. They differ in where a call lives between the reception and its end.

| | A. A line in memory, and a call kept by the journal on the command's request | B. A table of calls |
|---|---|---|
| The reception | puts the call into the line and returns | inserts the row and returns |
| A message during a command | taken at once | taken at once |
| The order | the line's | the row's sequence |
| Stored | `command.kept` and `command.ended` of a switch alone: identifier, channel, address, command | a table `command_calls`: sequence, origin, channel, address, command and the words of every call, deleted when the command returned |
| A command's words | in memory only; never in a table | not in the journal, but at rest in the table: the key of `/key` in plain text until its command returned, and in the database's log and backups after |
| A switch cut short | the next core runs the kept call without words and answers `Engine: <name>` with the choices | the next core runs `/engine <name>` again with its words, as today |
| Another command cut short by a stop | not run again; logged | run again by the next core, as today |
| Added | one field of the port, two event types and their fold | a table and its migration, a port of the calls with its double and its contract suite, an adapter of Postgres, their wiring |
| Deleted | the run of a command in `accept`; the return of the context's error by the engine command | the same |

**Recommended: A.** One fact has to outlive the core, a switch under way, and A stores that fact and nothing else.
B stores every command to carry that one fact, puts a key at rest outside the sealed store of secrets, and adds a
table, a port and an adapter. What A gives up is the second run of a command other than a switch after a restart
during it.

*Rejected, a third:* A with the words of the kept call in `command.kept`, so that the next core runs
`/engine <name>` as today. The words of a command would enter the journal, which the brief forbids without
exception.

## Risks

- [A command cut short by the core's stop, or waiting behind it, is lost unless it kept its call] → the log holds
  `command failed` or `command not run` with the message and the command; the owner got no reply and sends it
  again. A deployment restarts the core, so this is the moment of every deployment.
- [A core restarted during a switch for another reason, before the node switched] → it answers
  `Engine: <the engine it still runs on>` with the choices, and the node may still switch after it: the owner then
  gets the answer of the kept call from that core and nothing after the second restart, since the call was ended.
- [A core killed after `command.kept` and before the node was asked] → the next core answers `Engine: <its engine>`
  to a switch that never began.
- [A message the platform delivers twice runs its command twice] → as today; a core killed between the handing over
  and the next poll.
- [A reply of `/<name> failed:` carries the text of an error of Duq's own store] → as `Turn failed:` does.
- [Two sign-ins of one server begun at once both ask the authorization server] → one link is kept and given to
  both; the other exchange is ended.
- [A store that does not answer holds the write of a link up to `DUQ_CONNECTORS_SIGNIN_TIMEOUT`] → the request that
  began the sign-in ends with its own context before that.

## Migration Plan

No migration. A journal written before this change holds no `command.kept`. A rollback to the version before
does not start on a journal that holds `command.kept`, an event of no turn it knows: roll back only before the first
switch of the engine on the new version, or roll forward.
