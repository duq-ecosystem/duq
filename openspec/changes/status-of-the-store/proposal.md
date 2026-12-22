## Why

"The credential is good" is decided in three places, and one status mixes a fact of the store with an answer of a
system outside Duq.

- The installer's question checks an answer with the platform (`install.askCredential`).
- `duq credential --status` reads the store and then asks the platform (`provision.CredentialAccepted`).
- The core checks the channel at its start (`server.run`, `ch.Check`).

The same holds for the engine: `duq login --status` is the adapter's `SignedIn`, which asks the provider for the
`native` engine and the vendor's CLI, which asks Google, for `antigravity`.

A deployment reads these statuses twice, in the question it asks first and in the `duq install` it starts. A call that
fails is neither yes nor no, so one dropped connection ends a deployment: the run of the commit `a7244c9` ended with
`getMe: ... connection reset by peer`, and `master` and production parted until the next push. A deployment has no
reason to ask: it got the question by sharing the status of an installer on a terminal, the only one who can act on
the answer.

The owner's decision: a deployment checks only that the keys are kept.

What this change makes of it is the tech lead's decision. A run without a terminal asks no system outside Duq,
neither the channel's platform nor the engine's runtime or provider: it reads only what Duq itself keeps. The
Antigravity adapter keeps nothing of its sign-in, so a run without a terminal does not ask that sign-in at all, and a
lost one shows at the first turn as `the engine is signed out`. The core checks the channel's token itself at its
start; nothing else is added.

## What Changes

- `--status` of `duq credential` and of `duq login` answers a fact Duq itself keeps, and asks nothing outside it:
  a credential of the default channel is kept; the engine's sign-in is kept.
- A new flag of the two commands, `--accepted`, asks the system outside Duq: whether the platform accepts the kept
  credential; the adapter's own question of whether it is signed in. It is what `--status` did before.
- The installer asks `--accepted` on a terminal and `--status` without one. That is the one place where the installer
  asks a system outside Duq about what is kept, beside the check of an answer to its question. `duq deploy`, the
  question it asks first and the `duq install` it starts read `--status` alone.
- A kept sign-in exists only for an engine adapter that declares it (`Credentials`). `duq login --status` of any
  other is the error `DUQ_ENGINE: the engine keeps no sign-in`. A run without a terminal does not ask the sign-in of
  such an engine and does not run it; a lost sign-in shows at the first turn.
- The refusal of a deployment names what is kept: `the installation needs its owner (credential kept: <true|false>,
  owner paired: <true|false>, sign-in kept: <true|false>): run the install command on a terminal`, without the last
  part for an engine that keeps no sign-in.
- `install.Unattended` is `unattended`: the package's tests reach it by `export_test.go`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `secrets`: what `duq credential --status` answers; the flag `--accepted`.
- `install`: which flag the installer asks with, on a terminal and without one; the port `Stack`.
- `signin-terminal`: what `duq login --status` answers; the flag `--accepted`.
- `engine-native`: the kept key is the kept sign-in; the provider is asked by `--accepted`.
- `signin-native-screens`: the flag in the scenario of a missing executable.
- `foundation`: what a deployment asks the installation first.

## Requirements of open changes this change builds on

Each MODIFIED requirement is written from its latest text. This change is archived after the changes named.

| Capability | Requirement | Latest text in |
|---|---|---|
| `secrets` | `The credential is kept by a command` | `pipeline-trust` (MODIFIED) |
| `install` | `The installer signs the engine in` | `pipeline-trust` (MODIFIED) |
| `install` | `The port Stack of the installer` | `pipeline-trust` (MODIFIED) |
| `install` | `The use cases of internal/provision` | `ports-true` (ADDED) |
| `install` | `The installer gives the channel's credential to the store of secrets` | `openspec/specs` |
| `signin-terminal` | `The command duq login` | `pipeline-trust` (MODIFIED) |
| `engine-native` | `The key is the sign-in of the native engine` | `pipeline-trust` (MODIFIED) |
| `signin-native-screens` | `The configuration of signin-native-screens` | `openspec/specs` |
| `foundation` | `A deployment asks the installation before it replaces anything` | `deploy-asks-first` (ADDED) |

## Impact

Code: `internal/programs` (`AcceptedFlag`), `cmd/duq` (`credential.go`, `login.go`, `install.go`),
`internal/install` (`install.go`: `Options.Terminal`, `readStatuses`; `deploy.go`: `unattended`; `ports.go`:
`Stack.Status`; `compose`: `Stack.Status`), `internal/engine/adapter` (the comments of `SignedIn` and
`Credentials`).

Stored: nothing. No table, no variable, no dependency is added; no value changes its form.

Deliberately absent:

- **A credential given in the installer's environment is kept as it is.** The variable the channel's adapter names is
  handed to the store without the check an answer to the question gets, as before this change. Whether it is checked
  with the platform before it is kept is not decided; it is not to be guessed. The core refuses a credential the
  platform refuses at its start.
- **No reading of the text of the Antigravity CLI.** `agy login --status` of the version 1.5.32 ends with the exit
  status 1 both when it is signed out and when it could not verify its saved credentials, and tells the two by the
  text of its standard error alone (`design.md`). The adapter reads the exit status as before: 1 is signed out. After
  this change the question is asked on a terminal only, so a network that fails there starts the sign-in again and
  ends no deployment. The vendor's text is not parsed.
- No retry of a call to the platform or to the provider, no time limit beside the ones that exist, no cache of an
  answer.
- No check of the engine's sign-in at the core's start. A sign-in the engine refuses fails the turn.
- No status of a kept sign-in for an adapter that keeps none: nothing of a vendor's own files is read.
- No sign-in of an engine that keeps no sign-in in a run without a terminal: its sign-in needs its owner's terminal.
