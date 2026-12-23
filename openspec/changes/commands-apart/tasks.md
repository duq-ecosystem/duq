Each task of sections 1 to 4 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run.

## 1. A command in the journal's order

- [x] 1.1 `Pipeline: The events of a command are read as they are stored`: the test fails (the fold refuses
  `command.received`); D-2: the two events, their stored forms, their fold and `next` in `events.go`
- [x] 1.2 `Pipeline: A message handed over while a command runs is in the journal before the command ends`: the
  test fails (the handing over of `/probe` does not return while the command waits); D-1 and D-2: `accept` appends
  the event with the words kept by the ledger, `advance` runs the command and appends its end
- [x] 1.3 `Pipeline: A command waits for the turn before it, and the turn after it for the command`; regression
  after 1.2
- [x] 1.4 `Pipeline: A command handed over twice runs once`; regression after 1.2
- [x] 1.5 `Pipeline: A command leaves a pending approval pending`; regression
- [x] 1.6 `Pipeline: The words of a command are in no event and no line of the log`; regression
- [x] 1.7 `Pipeline: The agent runs a command it was given` and `Pipeline: The engine command leaves the journal as
  it was`, as the delta words them; `Pipeline: A press on a choice runs its command`, `Pipeline: A stranger's
  press runs nothing`, `Pipeline: A stranger's press and an unknown choice are ignored`, `Pipeline: A reply with
  choices is plain text in a channel without buttons`, `Pipeline: The words after a command reach it` stay green; a
  test that read a command's reply right after the handing over waits for it by `synctest.Wait`

## 2. A failure, a stop and a restart

- [x] 2.1 `Pipeline: A command that fails is told, and the next one runs`: the test fails (the runner ends with
  the command's error); D-3. `TestACommandThatStopsTheCoreEndsTheRunWithoutAnError` and the test of
  `Pipeline: A command that fails leaves its message unconfirmed` go with the path they held
- [x] 2.2 `Pipeline: A command that returns a cancelled context of its own leaves the core running`; regression
  after 2.1, the test of F194
- [x] 2.3 `Pipeline: A reply the channel does not take ends the command`; regression
- [x] 2.4 `Pipeline: A stop ends the running command and leaves it without an end`; regression
- [x] 2.5 `Pipeline: A command the stop cut short is told by the next core and run by none`: the test fails (the
  second core sends nothing of the commands); D-4: the fixed text
- [x] 2.6 `Pipeline: A cut command the core no longer has is told by its name`; regression after 2.5
- [x] 2.7 `Pipeline: A command that resumes answers its cut call itself`: the test does not compile (no
  `command.Resumer`); D-4
- [x] 2.8 `Pipeline: The engine command resumes with the engine and the choices`: the test does not compile (no
  `Resume`); D-4 in `enginecommand`
- [x] 2.9 `Pipeline: A switch cut short by the end of the core says nothing more`: the test fails (`Run` returns
  the context's error); D-4
- [x] 2.10 `Pipeline: The engine the core runs on is answered without the node`, `Pipeline: The node's error of a
  switch is told to the owner`, `Pipeline: A node that is not connected is told`, `Pipeline: A switch that did not
  restart the core is told` stay green

## 3. Whose sign-in stands

- [x] 3.1 `Pipeline: The store of connectors keeps its contract in memory`, the case "a second link set while one
  is held returns the first and leaves it held": the suite does not compile (`SetSignIn` returns one value); D-6:
  the port, the store in memory, the statement of Postgres; the suite against Postgres in `test/integration`
- [x] 3.2 `Pipeline: A sign-in of one server does not wait for a slow one of another`: the test fails (the
  connection of `b` waits for `SignIns.one`); D-6: `one` goes
- [x] 3.3 `Pipeline: A request for a sign-in ends with its context`; regression after 3.2, the test of F195
- [x] 3.4 `Pipeline: Two sign-ins of one server begun at once give one link`: the test fails (the first request is
  answered `its sign-in was stopped`); D-6 and D-7: the end "another sign-in stands", `replace` goes, the
  beginning of a sign-in ends no wait
- [x] 3.5 `Pipeline: An ended wait and a removal leave no entry`: the test fails (two entries); D-7
- [x] 3.6 `Pipeline: A removed connector ends its wait`, `Pipeline: A second request gets the same link`,
  `Pipeline: A sign-in stopped before its link answers the request that began it`, `Pipeline: A sign-in that began
  is kept when its link is given`, `Pipeline: A store that cannot keep that a sign-in began gives no link` stay
  green

## 4. The start limit

- [x] 4.1 `Pipeline: A link given in time is kept and given whatever the store takes`: the test fails (the store's
  context ends when the start limit passes, and the connection returns `context canceled`); D-8
- [x] 4.2 `Pipeline: A link given after the start limit is not kept`; regression after 4.1
- [x] 4.3 `Pipeline: A sign-in that ends well is told as the connection whatever its start took` stays green

## 5. Checks

- [x] 5.1 `AGENTS.md`: the rows of `internal/command`, `internal/agent` and `internal/connectors/manager`; the
  comments of the port `command.Command`
- [x] 5.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`,
  `go test -race -count=1 ./test/integration/...`, `govulncheck`, `openspec validate --all --strict`
- [x] 5.3 The description of the pull request gives, for `internal/agent`, `internal/command`,
  `internal/command/enginecommand`, `internal/connectors` and `internal/connectors/manager`, the lines of working
  code and the linter's findings before and after
- [x] 5.4 The checks of the pull request are green, and it is merged by rebase

## 6. Production

- [x] 6.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [x] 6.2 `A message sent while a command runs is taken at once`
- [x] 6.3 `A command sent during a turn answers after the turn`

The task 6.4 (`A command cut short by a restart is told`) is removed: `commands-are-inputs` replaced what it expects
by `A command cut short by a restart is answered after it`, verified on production by its task 5.1.

- [x] 6.5 `A key given by a command is in no event`: seen on production on 23.12, version 0.3.5.4, with the server
  `ai.bowmark/bowmark`, which asks for a key and takes any word
- [x] 6.6 `A press switches the engine`
- [x] 6.7 `A name switches the engine`
- [x] 6.8 `A message sent during a switch is answered by the new core`
- [x] 6.9 Of `The switched engine is kept in the configuration alone`: `.env` names the engine, and the journal
  holds the command as one input with its closed turn
- [x] 6.9.1 The same scenario: the stack recreated after the switch by two deployments, `.env` names the engine
  switched to, and Duq answers on it
- [x] 6.9.2 Left of 6.9: the same scenario: the core that starts answers `/engine` with the engine switched to and
  sends nothing by itself: seen on production on 23.12, version 0.3.5.4
- [x] 6.10 `The owner switches the engine as before`, `The owner lists the connectors as before` and
  `The owner talks to Duq, approves an action and runs a command as before`
- [ ] 6.11 Archive the change: `openspec-archive-change`, after `signin-kept`, `sign-in-return`, `audit-faults`,
  `connector-error-kinds` and `send-outcome`
