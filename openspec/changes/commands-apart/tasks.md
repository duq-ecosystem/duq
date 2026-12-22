Each task of sections 1 to 4 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run. The mechanism is A of `design.md`.

## 1. The reception takes and returns

- [ ] 1.1 `Pipeline: A message handed over while a command runs is in the journal before the command ends`: the
  test fails (the handing over of `/probe` does not return while the command waits); D-1: `intake.accept` puts the
  call into the line, the commands' part of `command.go` runs it, `Run` starts the part
- [ ] 1.2 `Pipeline: The second command begins after the first returned` (D-2); regression after 1.1
- [ ] 1.3 `Pipeline: A command is answered while a turn runs`; regression
- [ ] 1.4 `Pipeline: A command that fails is told, and the next one runs`, and `Pipeline: A command that fails
  leaves its message handed over` as the delta words it: the test fails (the error is logged by nobody and nothing
  is sent); D-3. `TestACommandThatStopsTheCoreEndsTheRunWithoutAnError` and the test of
  `Pipeline: A command that fails leaves its message unconfirmed` go with the path they held
- [ ] 1.5 `Pipeline: A command that returns a cancelled context of its own leaves the core taking messages`;
  regression after 1.4, the test of F194
- [ ] 1.6 `Pipeline: A stop ends the running command and names the waiting one`: the test fails (no
  `command not run`); D-3
- [ ] 1.7 `Pipeline: The agent runs a command it was given`, `Pipeline: A press on a choice runs its command`,
  `Pipeline: A stranger's press runs nothing`, `Pipeline: A reply with choices is plain text in a channel without
  buttons`, `Pipeline: The words after a command reach it` stay green; a test that read a command's reply right
  after the handing over waits for it by `synctest.Wait`

## 2. A kept call

- [ ] 2.1 `Pipeline: The events of a kept call are read as they are stored`: the test fails (the fold refuses
  `command.kept`); D-4: the two events, their stored forms and their fold in `events.go`
- [ ] 2.2 `Pipeline: A kept call the core's stop cut short is run without its words by the next core`: the test
  fails (`command.Call` has no `Keep`); D-4: `Call.Keep`, the appends of the ledger, the end after `Run`, the kept
  calls in `Start`
- [ ] 2.3 `Pipeline: A kept call that ended is not run again`; regression after 2.2
- [ ] 2.4 `Pipeline: A kept call of a command the core does not have stops the start`: the test fails (the start
  returns nil); D-4
- [ ] 2.5 `Pipeline: The words of a kept call are in no event and no line of the log`; regression
- [ ] 2.6 `Pipeline: A switch cut short by the end of the core stays kept`: the test fails (`Run` returns the
  context's error, and nothing was kept); D-4 in `enginecommand`
- [ ] 2.7 `Pipeline: A switch whose call cannot be kept is not asked`: the test fails (the switch is asked)
- [ ] 2.8 `Pipeline: The engine the core runs on is answered without the node` (no call is kept),
  `Pipeline: The engine command leaves the journal as it was`, `Pipeline: The node's error of a switch is told to
  the owner`, `Pipeline: A node that is not connected is told`, `Pipeline: A switch that did not restart the core
  is told` stay green

## 3. Whose sign-in stands

- [ ] 3.1 `Pipeline: The store of connectors keeps its contract in memory`, the case "a second link set while one
  is held returns the first and leaves it held": the suite does not compile (`SetSignIn` returns one value); D-6:
  the port, the store in memory, the statement of Postgres; the suite against Postgres in `test/integration`
- [ ] 3.2 `Pipeline: A sign-in of one server does not wait for a slow one of another`: the test fails (the
  connection of `b` waits for `SignIns.one`); D-6: `one` goes
- [ ] 3.3 `Pipeline: A request for a sign-in ends with its context`; regression after 3.2, the test of F195
- [ ] 3.4 `Pipeline: Two sign-ins of one server begun at once give one link`: the test fails (the first request is
  answered `its sign-in was stopped`); D-6 and D-7: the end "another sign-in stands", `replace` goes, the
  beginning of a sign-in ends no wait
- [ ] 3.5 `Pipeline: An ended wait and a removal leave no entry`: the test fails (two entries); D-7
- [ ] 3.6 `Pipeline: A removed connector ends its wait`, `Pipeline: A second request gets the same link`,
  `Pipeline: A sign-in stopped before its link answers the request that began it`, `Pipeline: A sign-in that began
  is kept when its link is given`, `Pipeline: A store that cannot keep that a sign-in began gives no link` stay
  green

## 4. The start limit

- [ ] 4.1 `Pipeline: A link given in time is kept and given whatever the store takes`: the test fails (the store's
  context ends when the start limit passes, and the connection returns `context canceled`); D-8
- [ ] 4.2 `Pipeline: A link given after the start limit is not kept`; regression after 4.1
- [ ] 4.3 `Pipeline: A sign-in that ends well is told as the connection whatever its start took` stays green

## 5. Checks

- [ ] 5.1 `AGENTS.md`: the rows of `internal/command`, `internal/agent` and `internal/connectors/manager`; the
  comments of the port `command.Command`
- [ ] 5.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`,
  `go test -race -count=1 ./test/integration/...`, `govulncheck`, `openspec validate --all --strict`
- [ ] 5.3 The description of the pull request gives, for `internal/agent`, `internal/command`,
  `internal/command/enginecommand`, `internal/connectors` and `internal/connectors/manager`, the lines of working
  code and the linter's findings before and after
- [ ] 5.4 The checks of the pull request are green, and it is merged by rebase

## 6. Production

- [ ] 6.1 Deploy: the job `release` is green, and `GET /health` reports the commit
- [ ] 6.2 `A message sent while a command runs is answered`
- [ ] 6.3 `A key given by a command is in no event`
- [ ] 6.4 `A press switches the engine`
- [ ] 6.5 `A name switches the engine`
- [ ] 6.6 `A message sent during a switch is answered by the new core`
- [ ] 6.7 `The switched engine is kept in the configuration alone`
- [ ] 6.8 `The owner talks to Duq, approves an action and runs a command as before`
- [ ] 6.9 Archive the change: `openspec-archive-change`, after `signin-kept`, `sign-in-return`, `audit-faults`,
  `connector-error-kinds` and `send-outcome`
