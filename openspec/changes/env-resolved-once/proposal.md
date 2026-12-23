## Why

The review of second mechanisms of 2026-12-22 names, in the installer, what is held or decided twice beside a main
one. One of its findings that were still open holds against the code and needs no decision of the owner:

- **The variables of `.env` are resolved in four layers, and the installer parses its own text.** `configuration`
  held the existing `.env`, the environment, what the run found out and `.env.example`, and answered each question by
  walking them again (`current`, `value`). The values of the variables existed only as the text of `.env`:
  `configure` built the text and then parsed it back (`parseEnv(text)`) to learn what it had just decided.

## What Changes

A refactoring: the `.env` an installation and a switch write is the same text, and no requirement is added.

- What the installation has of each variable is decided once, by `resolve`, when the existing `.env` and the
  environment are read: one map of values. What the run finds out is written into the same map.
- The variables of `.env` are a map, `configuration.variables`, with what the installer derives for the engine; the
  text of `.env` is written from it by `envText`. The installer keeps the map it wrote from and parses nothing back.
- `configuration.current`, `configuration.text`, `newConfiguration` and the fields `existing`, `env` and `found` go.

The other findings of the review about the installer that were still open were checked against the code and are
left, each for the reason given:

- **Two questions of a status, `--status` and `--accepted`, and the case without a terminal.** A decision of the
  owner in force: only an installer on a terminal asks a system outside Duq about what is kept (`install`, by
  `status-of-the-store`). One question for both changes what a deployment or an installer on a terminal does.
- **`unattended` asks what `Run` asks again.** A requirement in force: a deployment asks the installation before it
  replaces anything (`foundation`, by `deploy-asks-first`), and the installer cannot ask before it writes, for every
  step before the start runs in the image the written `.env` names. Both read the statuses by one function,
  `readStatuses`.
- **`Switch` is a second path of an installation.** It holds no rule of its own: the engine is the environment of
  `resolve`, as `DUQ_ENGINE` is of an installation, and the text of `.env` and the start of the stack are the
  installer's functions. What it leaves out — every question, the vendor's installer of a runtime, the sign-in, the
  node, `compose.yaml` — is what `install` says a switch does not do (`One command switches the engine`, `A switch
  that cannot be made changes nothing`).
- **`internal/provision` only forwards.** Judged in `installer-one-dialogue`: four of its five functions hold a
  rule, and `architecture` names the package for the use cases of the installation.
- **The name of the channel is resolved twice.** It is resolved once, by `channelInstall`; the other place is the
  menu of the question, which offers the channels that implement the pairing and resolves no name.
- **Three forms of an interruption.** They are two things the owner sees and one signal: an interruption of Duq's
  own question prints `duq: interrupted` (`An interrupt ends the installer at a question`), and one of a dialogue in
  a container prints no line of the installer's own, for the command in the container has printed it (`A dialogue in
  the container has the installer's terminal`). One form prints the line twice or not at all.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes: the order of preference of a variable, the variables the installer derives and the
text of `.env` stay as `install` states them.

## What is stored

Nothing. No table, no column, no secret, no variable.

## What is deliberately absent

- A change of the order of preference of a variable, of a question, or of the text of `.env`.
- A change of `Switch`, of the statuses or of the forms of an interruption.

## Impact

Code: `internal/install` (`config.go`; the calls in `install.go`, `engine.go`, `switch.go`). Configuration: none.
Dependencies: none. Migrations: none.
