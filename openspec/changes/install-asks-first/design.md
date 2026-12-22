## Context

`internal/install/compose` is the one place where the installer starts a program. `Host.run` gives a program the
environment of `Host.Environ` and the standard input its caller hands it. Seven callers hand it: `InCore` its text,
`Status`, `Pull` and the three commands of `CopyProgram` nothing, and `Compose`, `Dialogue` and `Machine.Run` the
field `Host.In`, the installer's own input. Of those three only `Dialogue` runs a program that asks its owner.

`cmd/duq` builds the host by `host(dir, in)`: the installer and the switch with the input of the process, the
deployment with none, so that the `duq install` it starts through `Machine.Run` has no terminal.

Read on Docker Compose v2.40.3: `docker compose --project-directory <dir> --file - config` prints the configuration
of the Compose file on its standard input, and fails with `empty compose file` on an empty one.

## Decisions

- **D-1 A command names its input.** `Stack.Compose` and `Machine.Run` hand `Host.run` no input, as `Status`, `Pull`
  and `CopyProgram` do. `Dialogue` hands it the installer's, `InCore` its text. `os/exec` gives a program without an
  input the null device.
- **D-2 The input belongs to the stack's dialogues.** `Host.In` goes. `Stack` gains `In`, read by `Dialogue` alone;
  `Machine` holds no input.
- **D-3 One host.** `program.host(dir)` has no parameter for the input, and makes the environment of its programs
  itself: `machineEnvironment`, which had this one caller, goes into it. The installer builds
  `compose.Stack{Host: p.host(dir), In: p.in, Terminal: …}`; the switch and the deployment build
  `compose.Stack{Host: p.host(dir)}`, for neither holds a dialogue. The `duq install` of a deployment is started by
  `Machine.Run`, so its input is empty by D-1, as it was by the parameter. `program.deployment(dir)` returns the
  options of a deployment, as `program.installation(dir)` returns the installer's: `deploy` calls `install.Deploy`
  with them.
- **D-4 The order stays.** `install.Run` writes `compose.yaml` and `.env`, then asks the stack; `install.Deploy` asks
  the installed stack, then replaces; `install.Switch` reads `.env`, then replaces it. The proposal gives the three
  reasons the first cannot be turned. `refuseTakenProject`, `Unattended` and the removal in `start` are not touched.
- **D-5 The filter of the environment and `Plain.ask` do what they did,** for the reasons of the proposal.

## Structure

| Package | What changes | Decision |
|---|---|---|
| `internal/install/compose` | `Host` loses `In`; `Stack` gains `In`; `Compose` and `Run` hand no input | D-1, D-2 |
| `internal/install` | The comments of `Stack`, `Stack.Compose` and `Machine.Run` say what input a program has | D-1 |
| `cmd/duq` | `host(dir)`, with the filter of the environment in it; `install.go` gives the stack the input of the process; `switch.go` and `deploy.go` give none; `deployment(dir)` in `deploy.go` | D-3 |

No package, port, method, table, secret, variable or library is added. The ports `install.Stack` and
`install.Machine` keep their methods and signatures. No rule of `.golangci.yaml` changes: `internal/install/compose`
and `cmd/duq` import what they imported, and `cmd/duq/install.go` no longer imports `io`.

Libraries: `os/exec` of the standard library; `Cmd.Stdin` nil is the null device
(<https://pkg.go.dev/os/exec#Cmd>).

## Tests

- `Pipeline: A command of the stack reads nothing of the installer's input` is a test of `test/compose`: what a
  started program reads is shown only by starting one. It builds `compose.Stack` with an input that holds a Compose
  file and runs `Compose` with `--file - config`. It was seen to fail on the code of before, where the command
  printed the configuration of that file.
- `Machine.Run` was shown the same way before D-2, by a `compose.Machine` whose input held a line and the program
  `cat`, seen to fail and then to pass. After D-2 a `Machine` holds no input, so the test has no subject and is not
  kept.
- `Pipeline: A variable of Duq in the installer's environment reaches no program it starts` (`pipeline-trust`) calls
  `host` without the parameter, and reads the environment of the stack and of the machine of `deployment` too. It
  runs no `duq deploy` (`test-pyramid`: `The deployment has no test`).

## Alternatives

- **Ask the statuses in `duq install` before it writes.** Refused: the proposal's three reasons. It was refused in
  `deploy-asks-first` for the third of them.
- **Give a started program a list of variables in place of the environment without `DUQ_*` and `COMPOSE_*`.**
  Refused: the list would be what Docker reads of a machine.
- **One options struct and one builder of `cmd/duq` for the installer, the switch and the deployment.** Refused:
  `pipeline-trust` took the switch out of the installer's builder, which measures a terminal and builds a screen, a
  machine and the channels a switch does not use.
- **Name the environment the node gives `duq switch`.** Refused here: `duq switch` needs the machine's `PATH` and
  `HOME`, and what it starts is already given the machine's variables only.

## Risks

- [An installer of a runtime that asks on its standard input finds it empty] → both installers of today are
  `curl … | bash`, whose shell reads the script from the pipe; under the styled screen the output of a step is shown
  only when it fails, so a question of theirs was never seen.
- [`docker compose up` or `duq-node install` reads its input] → neither does: a deployment has run both with an
  empty input since `duq deploy` exists.
