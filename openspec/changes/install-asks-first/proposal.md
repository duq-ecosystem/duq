## Why

A review of the fixes of the installer named three places that were fixed more than once, each by a guard written
together with its requirement, and one origin under each: an installation writes its files before it reads the
statuses of its stack; a program the installer starts is given the installer's environment and input by default; a
question of the plain screen is read in a goroutine of its own. This change takes each of the three to the code and
the specs. One is an origin, and it goes. The two others are not, and the change says why, so that they are not
taken for one again.

**The input by default is an origin.** `Stack.Compose` and `Machine.Run` give the program they start the installer's
standard input, whatever the program is: `docker compose ls`, `rm` and `up`, the installer of a runtime,
`duq-node install`, the `duq install` of a deployment. A status command was given it too, took the answer piped to
the installer, and was then given no input by a fix of that one command. A deployment, which has no owner at its
input, was given a second way to build its stack, `host(dir, nil)` beside `host(dir, in)`. Each command that must
not read the owner's answers is told so one by one, and the next one is not.

**The order is not one.** A status is asked by `docker compose run` in the install directory: in the image `.env`
names, with the keys `.env` holds, in the service `compose.yaml` declares.

- A new installation has no file to ask by, and the keys it generates are in `.env` before a database is made with
  them; without that a run that ends loses them.
- An installation whose engine the run changes (`DUQ_ENGINE` in the environment of the install command) is asked
  whether the new engine is signed in, and the files of before do not run that engine.
- An upgrade is run by the new program. Asked before the files are written, the image of before would answer the
  installer of after. The two do not always speak alike: the exit status of the answer no went from 1 to 3
  (`pipeline-trust`), and an installer that asked the image of before would have read every no as a failure.

So the statuses do not decide what `duq install` writes; they decide what it does in the stack afterwards, and they
are asked by the program whose image answers. Each command already reads what decides its own write before it
writes: `duq deploy` reads `.env` and the three statuses of the installed stack before it replaces `duq`
(`deploy-asks-first`); `duq install` reads `.env`, for a new installation the machine's Compose projects
(`install-faults`), and every answer and check of the configuration before it replaces `compose.yaml` and `.env`
(`pipeline-trust`); `duq switch` reads `.env` and the runtime before it replaces `.env`. The removal of the runtime's
service is in `start`, the one function the installer and the switch start the stack through.

**The filter of the environment is not one.** `compose.Host.Environ` is the whole environment of a started program
since `root-wiring`; nothing of the process is inherited. What it holds is the installer's environment without the
variables `DUQ_*` and `COMPOSE_*`: Docker Compose takes a variable of its own process before the same variable of
`.env`, so a variable of the stack must not reach it. The other way to say it, a list of the variables to pass, is a
list of what Docker reads of a machine (its host, its context, its configuration directory, a proxy), which this
repository cannot hold.

**The read of a question is not one.** A question of the plain screen starts one read and waits for its line or for
the end of its context, because a read of a terminal cannot be cancelled. One reader for every question must be asked
for each line, so that it reads nothing ahead of a question (a dialogue in a container reads the same input next),
and must keep the read a cancelled question left: more code and one more state, for a case that does not occur, as a
cancelled question ends the installer.

## What Changes

- `Stack.Compose` and `Machine.Run` start their program with an empty standard input. The installer's input is the
  standard input of a dialogue in a container (`duq pair`, `duq login`) and of no other program; `InCore` gives its
  text, as before.
- `compose.Host` holds no input. `compose.Stack` holds the input of its dialogues. `cmd/duq` builds the host of the
  installer, of the switch and of the deployment by one function without a parameter for the input, which is also
  the one place that leaves the variables `DUQ_*` and `COMPOSE_*` out; the options of a deployment are built by a
  function of their own, so that a test reads what its programs are given.

What the owner observes is unchanged: the installer asks, pairs, signs in and starts as before; a deployment is
refused or deployed as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: a program the installer starts reads the installer's input only when it is a dialogue.

## Requirements of open changes this change builds on

One requirement is added, and none is modified. `pipeline-trust` modifies `The port Stack of the installer` and
`The ports Machine and Core of the installer` and adds `The installer's programs are given the machine's variables
only`; their texts stay the latest, and nothing here contradicts them: they name the standard input of `InCore` and
the terminal of `Dialogue`, and say nothing of the input of another command. `deploy-asks-first`, `install-faults`,
`install-script-whole` and `pair-status-store` are untouched: no guard of theirs is removed.

## Impact

Code: `internal/install/compose` (`Host`, `Stack`, `Compose`, `Run`), `internal/install` (the comments of the ports
`Stack` and `Machine`), `cmd/duq` (`install.go`, `switch.go`, `deploy.go`). Tests: `test/compose`. Documents: the row
of `internal/install/compose` in `AGENTS.md`.

Stored: nothing. No table, no secret, no file and no variable is added. Dependencies: none.

Deliberately absent:

- No change of the order of `duq install`, `duq switch` or `duq deploy`, and no guard removed: `refuseTakenProject`,
  `Unattended` and the removal of the runtime's service stay where they are. What would turn the order of
  `duq install` is a second place for the new configuration, from which the stack is asked before the files of the
  install directory are replaced, or statuses that one version asks of another and about an engine the installation
  is not on. No spec names either mechanism, and this change adds neither.
- No list of the variables a started program is given: the environment without `DUQ_*` and `COMPOSE_*` stays, made
  in the one function that builds the host.
- No reader of the plain screen that outlives a question.
- Nothing for `internal/node/host`, where the node starts `duq switch` with its own environment: `duq switch` gives
  the programs it starts the machine's variables only, by the same function as the installer.
