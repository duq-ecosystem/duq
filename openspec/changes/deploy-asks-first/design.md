## Context

`install.Deploy` pulls the image, replaces `duq` and runs the new program's `duq install` without a terminal.
`install.Run` writes `compose.yaml` and `.env` (`configure`), then reads the statuses of the stack, hands the
credential, gives the node's key, pairs the owner, signs the engine in, and starts the stack. A step that needs the
owner fails a run without a terminal after the three files were replaced.

## Decisions

- **D-1** The order of `install.Run` stays. Every step before the start runs in a container Docker Compose makes of
  the files of the install directory: `image: ${DUQ_IMAGE}` and the keys of `.env`. Asked of the old files, the steps
  of a new installer would run in the old image, which need not have them; kept out of the directory until the
  start, a database password or a store key generated in this run would be lost with a run that ends, after the
  database or a secret was made with it.
- **D-2** `install.Unattended(ctx, o, engine)` asks the stack of a deployment the statuses by `readStatuses`, the
  sign-in's in the service of the engine adapter named `engine`, and returns the error of the requirement when one is
  no; an error of a status is returned as it is. It writes nothing and starts nothing but the containers of the three
  statuses.
- **D-3** `install.Deploy` calls it after the pull and before the copy of `duq`, with `DUQ_ENGINE` of the `.env` it
  read. After the pull, so that a commit without an image is refused by the pull as before (`Deployment takes a
  commit of master only`); before the copy, the first thing a deployment replaces. The verification of the versions
  moves into a function of its own, `deployed`, which keeps `Deploy` within the linter's bound.
- **D-4** `readStatuses(ctx, stack, service, stdout, stderr)` is the one reader of the statuses; `Run` calls it in its
  step `Database`.
- **D-5** `DeployOptions` gains the stack and the engine adapters; `cmd/duq/deploy.go` gives it the stack of the
  install directory without an input and the adapters of the registry, as `switch.go` does.
- **D-6** The statuses are asked by the installed program of the installed stack: the program that deploys is the
  one whose image answers, so no version asks another.
- **D-7** `Unattended` is covered by unit tests over the stack in memory. `Deploy` itself has no test
  (`test-pyramid`: `The deployment has no test`): its call of `Unattended` is verified by the pipeline run that
  deploys and by the scenario on production.

## Structure

`internal/install`: `deploy.go` (`Unattended`, `deployed`, two fields of `DeployOptions`), `install.go`
(`readStatuses`, its call in `Run`). `cmd/duq/deploy.go` builds the options. No port, no package, no dependency, no
variable and no stored value is added; the port `Stack` is used as it is.

## Alternatives

- **Write the files right before the start.** Refused by D-1.
- **Put the old files back when a step before the start fails.** Refused: a second copy of the configuration and a
  restoring step, which would drop a key the run generated and used.
- **Ask the statuses in `duq install` before it writes.** Refused: the installer is the new program and the stack
  the old one; a status the old image does not have would end every upgrade over that version.
- **Sign the engine in after the start in an upgrade.** Refused: `The installer signs the engine in` says before.

## Risks

- [Three one-off containers more in every deployment] → a few seconds of the two minutes of the job `release`.
- [A status changes between the two questions] → the installer fails as before; stated in the proposal.
