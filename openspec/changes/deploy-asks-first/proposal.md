## Why

A deployment over an installation whose engine is signed out fails after it has replaced `duq`, `compose.yaml` and
`.env`. On production the pipeline deployed while the installation stood on a signed-out engine: `duq deploy`
replaced `duq`, its `duq install` replaced `compose.yaml` and `.env`, read that the engine is signed out, ran the
sign-in without a terminal and failed with `the Claude sign-in needs a terminal`. For two minutes `.env` named an
image the core did not run, and a switch of the engine in the chat then started the core on that image.

What the specs say. A failed sign-in fails the install before the stack is started (`install`: `The installer signs
the engine in`). A deployment that is stopped leaves each file whole, the old one or the new one, and the next one
repairs it (`foundation`: `A deployment is safe to repeat`). `duq deploy` changes nothing of the install directory
when the image cannot be pulled (`Deployment takes a commit of master only`). No requirement says what a deployment
does over an installation that needs its owner; the code found it out last.

The order inside `duq install` cannot be turned. Docker Compose reads the installation from the files of its
directory, and every step before the start — the three statuses, the credential, the node's key, the pairing, the
sign-in — runs in a container of the image `.env` names, with the keys `.env` holds: the files are written before
the first of them, or the steps of a new version run in the image of the old one, which may not have them, and a key
generated for a database is lost when the run ends. What a deployment can do is ask before it replaces: the
installed program asks the installed stack, which it matches by construction.

## What Changes

- After it pulled the commit's image and before it replaces anything, `duq deploy` asks the installation the three
  statuses the installer reads — the channel's credential kept, an owner paired, the engine signed in — and refuses
  an installation that needs its owner with
  `the installation needs its owner (credential kept: <true|false>, owner paired: <true|false>, engine signed in: <true|false>): run the install command on a terminal`.
  `duq`, `compose.yaml`, `.env` and the stack stay as they were.
- The statuses are read by one function for the installer and for the deployment.

Unchanged: `duq install` writes `compose.yaml` and `.env` before it asks the stack anything, and a run of it that
ends before the start leaves the new files beside the old stack; the next run goes on.

## Capabilities

### Modified Capabilities

- `foundation`: a deployment asks the installation before it replaces anything.

## Impact

Code: `internal/install` (`deploy.go`: `Unattended`, the verification of a deployment as a function of its own;
`install.go`: `readStatuses` takes the stack and the writers), `cmd/duq/deploy.go` (the stack and the engine
adapters of a deployment). Stored: nothing. Dependencies: none.

Deliberately absent:

- Nothing is put back after a failure: no copy of the old files is kept, and none is restored.
- No second place of the configuration: the steps before the start read no file but those of the install directory.
- `duq install` asks nothing before it writes; its order stays.

What remains impossible, said plainly: a status that changes between the deployment's question and the installer's
own (a switch of the engine in the chat in those seconds); a new version whose installer asks its owner something the
old version does not know of; a failure of Docker in a step before the start; a failure in the middle of
`docker compose up`. Each leaves the files of the new version beside the stack of the old one, and the next
deployment brings the installation to its commit (`A deployment is safe to repeat`).
