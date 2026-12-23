Each task of sections 1 to 4 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written. A scenario marked
"regression" may pass on its first run.

## 1. A command is an input and a turn

- [x] 1.1 `Pipeline: A command stands among the open turns in the journal's order`: the test fails (the fold
  refuses the kind `command`); D-1: `kindCommand` and `inputData.Words` in `events.go`
- [x] 1.2 `Pipeline: A command leaves the events of a turn`: the test fails (the journal holds `command.received`);
  D-1 and D-2: `intake` puts the input, `turns.run` gives the turn to `commands.run`, `turn.text` sends nothing of it;
  `ledger.call`, `ledger.words`, `ledger.end`, `ledger.mu`, `ledger.calls`, `ledger.receive`, `state.commands`,
  `state.command`, `call`, `commandData`, `endedData` and `commands.answer` go
- [x] 1.3 `Pipeline: A command and a press on a choice are recorded with their kind`; regression after 1.2
- [x] 1.4 The scenarios of `commands-apart` this delta words again, each on the events of a turn:
  `Pipeline: A message handed over while a command runs is in the journal before the command ends`,
  `Pipeline: A command waits for the turn before it, and the turn after it for the command`,
  `Pipeline: A command handed over twice runs once`, `Pipeline: A command leaves a pending approval pending`,
  `Pipeline: The agent runs a command it was given`, `Pipeline: A command that fails is told, and the next one
  runs`, `Pipeline: A command that returns a cancelled context of its own leaves the core running`,
  `Pipeline: A reply the channel does not take ends the command`,
  `Pipeline: A stop ends the running command and leaves it without an end`,
  `Pipeline: The engine command leaves an input of its kind and nothing for the model`,
  `Pipeline: The words of a command are in no line of the log`; regression after 1.2
- [x] 1.5 `Pipeline: The events of a command written before change nothing` and
  `Pipeline: A core on a journal with a command written before runs nothing of it`: the tests fail (the fold
  refuses `command.received`, whose case went in 1.2); D-6

## 2. A restart

- [x] 2.1 `Pipeline: A command the stop cut short is run by the next core with its words`: the test fails (the
  next core tells the fixed text); it passes with 1.2. The tests of the fixed text and of `command.Resumer` go
- [x] 2.2 `Pipeline: A cut command the core no longer has stops the runner`: the test fails (a nil command is
  called); D-5
- [x] 2.3 `Pipeline: The engine the core runs on is answered without the node`: the test fails (the node is asked
  and its error told); D-4 in `enginecommand`; `Resume` and its test go, and the text of `nodes.ErrNotConnected`
  is the owner's sentence
- [x] 2.4 `Pipeline: A stop ends the running command and leaves it without an end`, as the delta words it: the test
  fails (the journal holds a `turn.started`); D-2: the turn is started and finished in one append

## 3. A secret

- [x] 3.1 `Pipeline: The journal is given the words a keeper returned`: the test does not compile (no
  `command.Keeper`); D-3 in `command` and `intake`
- [x] 3.2 `Pipeline: A keeper that fails leaves nothing in the journal`; regression after 3.1
- [x] 3.3 `Pipeline: The key is kept when the message is handed over`: the test fails (the command `key` offers no
  `Keep`); D-3 in `manager`: the keeping, and the run of the three forms; `Manager.Key` goes, and its tests call
  the command
- [x] 3.4 `Pipeline: A key nothing waits for is not kept`,
  `Pipeline: A key whose command is run again goes on with the connection`, `Pipeline: An unknown form gets the
  usage`, `Pipeline: The key fills the declared value`; regression after 3.3

## 4. Documents and checks

- [x] 4.1 `AGENTS.md`: the rows of `internal/command`, `internal/agent` and `internal/connectors/manager`
- [x] 4.2 `go build ./... && go vet ./...`, `golangci-lint run`, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
- [x] 4.3 The sizes of `proposal.md` are the counted ones

## 5. Production

- [x] 5.1 On the production installation: `The owner switches the engine as before`,
  `The owner lists the connectors as before`, `The engine Duq runs on is answered at once`,
  `An unknown engine is refused in the chat`,
  `A switch without the program that switches is refused in plain words`, `A press switches the engine`,
  `A name switches the engine`, `A message sent during a switch is answered by the new core`,
  `The commands show and change the connections`, `An input is a fact of the journal with its kind`,
  `A command is a fact of the journal with its kind`, `A message sent while a command runs is taken at once`,
  `A command sent during a turn answers after the turn`, `A command cut short by a restart is answered after it`
- [x] 5.1.1 Of `The switched engine is kept in the configuration alone`: the stack recreated after the switch by two
  deployments, `.env` names the engine switched to, and Duq answers on it
- [x] 5.1.2 Left of 5.1: `A server with a key is connected`; `A key given by a command is in no event`, with a server
  that the key connects; of the scenario of 5.1.1, the core that starts answers `/engine` with the engine switched to
  and sends nothing by itself: seen on production on 23.12, version 0.3.5.4, with the server `ai.bowmark/bowmark`,
  which asks for a key and takes any word
