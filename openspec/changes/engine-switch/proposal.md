# Proposal

## Why

Switching the engine of an installation takes the whole install command with `DUQ_ENGINE` in its environment. It runs
the vendor's installer of the runtime again although the runtime is on the machine, asks the engine for its sign-in
status in a container of its own, and installs the node again. The owner tests every engine the same way and then
goes back to the main one, so a switch has to take seconds and one short command. The sign-ins already survive a
switch: the key of `native` stays in the store of secrets, and what `claude` and `antigravity` keep stays in the volume
`engine-data`.

## What Changes

- A new command of the installed program, `duq switch <engine>`, run on the server from the install directory. It
  writes the engine into `.env` together with the variables that follow from it, and starts the stack again. Nothing
  else of the installation is touched, and nobody is asked anything.
- The command never installs a runtime and never signs an engine in. A runtime that is not on the machine ends it
  before anything is changed, with the install command to run.

## What is stored

Nothing new. The engine of an installation stays in one place, `DUQ_ENGINE` of `.env`; the command writes it there
with `COMPOSE_PROFILES`, `DUQ_ENGINE_URL` and `DUQ_ENGINE_RUNTIME`, as the installer does. No table and no event.

## What is deliberately absent

- No switch from the chat, no menu and no button: the command runs on the server.
- No check of the sign-in before the switch. An engine that is signed out says so in its answer to the owner's first
  message, as it does today, and the install command signs it in.
- No way back by itself when the stack does not start on the new engine: the command fails with the error of Docker
  Compose and `.env` names the new engine; `duq switch` to the engine before starts the stack again.
- No installation of a runtime, no sign-in, no change of `compose.yaml`, of the image or of the node.
- No change of how the install command switches the engine.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: one command switches the engine of an installation and starts the stack, without the installer.

## Impact

- Code: `cmd/duq` (the command `switch`), `internal/install` (`Switch`), their tests. `AGENTS.md` and
  `docs/capabilities.md` name the command. No dependency, no variable, no migration.
