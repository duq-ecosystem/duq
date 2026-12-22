## Context

`install.Run` reads three statuses in its step `Database` (`readStatuses`), and so does the question a deployment
asks first (`install.Unattended`): `duq credential --status` and `duq pair --status` in the core's container, `duq
login --status` in the container that runs the engine. Before this change the first asked the channel's platform and
the third was the adapter's `SignedIn`.

What `SignedIn` of each adapter does:

| Adapter | `SignedIn` | Reaches |
|---|---|---|
| `native` | loads the kept key, then `GET <URL>/models` with it | the store, then the model provider |
| `claude` | loads the kept token | the file `credential` of the engine's directory |
| `antigravity` | runs `agy login --status` | the vendor's CLI, which asks Google |

## What the Antigravity CLI answers

Measured with `agy` of the version 1.5.32 (`agy --version`), `agy login --status`:

| Case | Exit status | Standard output | Standard error |
|---|---|---|---|
| Signed in, the network reachable | 0 | `Signed in as <account> (Google OAuth).` | empty |
| Signed in, no network | 1 | empty | `Error: could not verify saved credentials: Post "https://oauth2.googleapis.com/token": dial tcp: lookup oauth2.googleapis.com on <resolver>: dial udp <resolver>: connect: network is unreachable` |
| Signed out, with the network or without | 1 | empty | `Error: not signed in; run 'agy login' to sign in` |

The signed-in cases were measured with the CLI's storage in the keyring of the operating system, the signed-out case
with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` and an empty home directory, as the adapter runs it. A signed-in CLI opens a
connection to Google at every status; a signed-out one opens none. `agy login --help` names `--no-browser` and
`--status` and no flag of another output.

So the CLI verifies its saved credentials with its provider at every status, and it gives no way to tell "not signed
in" from "could not verify" but the text of its standard error: both end with 1.

## Decisions

- **D-1 Two questions, two flags.** `--status` answers a fact Duq itself keeps and asks nothing outside Duq.
  `--accepted` asks the system outside Duq. Both end with 0 for yes, `programs.StatusNo` for no and 2 on an error.
  The names are `programs.StatusFlag` and `programs.AcceptedFlag`.
- **D-2 What each command answers.**

  | Command | `--status` | `--accepted` |
  |---|---|---|
  | `duq credential` | the store keeps `channel/<default channel>` (`provision.Credential`) | it is kept and the channel's `Credential.Check` accepts it (`provision.CredentialAccepted`) |
  | `duq pair` | an owner is paired, a fact of the database, as before | no such flag |
  | `duq login` | `Config.Credentials.Load` reports a kept sign-in | the adapter's `SignedIn` |

- **D-3 What "the sign-in is kept" means for each adapter.** It is a declaration of the adapter, `Credentials`, not a
  branch by a name: `cmd/duq` decides in one place where an adapter that declares it keeps its sign-in
  (`credentials`), and `duq login --status` loads from there.

  | Adapter | `Credentials` | `--status`: the kept fact | `--accepted`: the adapter's question |
  |---|---|---|---|
  | `native` | yes | the row `engine/native` of the store of secrets | the provider accepts the kept key |
  | `claude` | yes | the file `credential` of the engine's directory | the same file; the CLI refuses a token at a turn, which removes it |
  | `antigravity` | no | none: Duq keeps nothing of this sign-in, the CLI's files are the vendor's | `agy login --status` |

  `duq login --status` of an adapter that keeps none is the error `DUQ_ENGINE: the engine keeps no sign-in`, the exit
  status 2: the installer never asks it.
- **D-4 The one place where the installer asks outside.** `install.Options.Terminal` says whether the installer runs
  on a terminal; `cmd/duq` sets it from `screen.Measure`, as it sets the terminal of the stack. `readStatuses` takes
  the adapter and the terminal: on a terminal it asks the credential and the sign-in with `--accepted`; without one
  with `--status`, and for an adapter without `Credentials` it asks no sign-in and takes the engine as needing none.
  The pairing is asked with `--status` in both. `unattended` calls `readStatuses` without a terminal, always.
- **D-5 A kept credential the platform refuses is asked again on a terminal.** There `duq credential --accepted`
  answers no, and `handCredential` asks, as for a credential that is not kept. Without a terminal the kept credential
  is not asked about: the core checks it at its start, and `docker compose up --wait` fails with the core's error.
- **D-6 The port.** `Stack.Status` takes the flag after the command. No second method: the two questions differ by
  one word of the command line.
- **D-7 The refusal of a deployment names what is kept.** `sign-in kept` replaces `engine signed in`; the part is
  left out for an adapter that keeps no sign-in, for it was not asked.
- **D-8 `unattended` is not exported.** Its only callers are `Deploy` and the package's tests, which reach it by
  `export_test.go` (`Unattended`), the usual form of Go. `Deploy` itself has no test (`test-pyramid`).
- **D-9 The Antigravity adapter's reading of its CLI stays.** The exit status 1 is signed out. The measurement above
  shows that only the CLI's text tells a failed verification from a signed-out CLI, and a vendor's text is not
  parsed (`proposal.md`). The comment of `antigravity.SignedIn` says what the CLI does.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `programs.AcceptedFlag` | New: the name of the flag | D-1 |
| `cmd/duq` `credentialCommand` | Declares both flags; `credentialKept` is new and reads `provision.Credential`; `credentialAccepted` is under `--accepted` | D-2 |
| `cmd/duq` `loginCommand` | Declares both flags; `signInKept` is new and loads `Config.Credentials`; `signedIn` is under `--accepted` | D-2, D-3 |
| `cmd/duq` `installation` | Gives `Options.Terminal` | D-4 |
| `install.Options.Terminal` | New field | D-4 |
| `install.readStatuses` | Takes the adapter and the terminal | D-4 |
| `install.Stack.Status`, `compose.Stack.Status` | Take the flag | D-6 |
| `install.unattended` | Was `Unattended`; its refusal | D-7, D-8 |
| `adapter.Adapter` | The comments of `SignedIn` and `Credentials` say where each is read | D-3 |

`provision.CredentialAccepted` stays: it is the one function that asks the platform about a kept credential, called
by `duq credential --accepted` alone. `internal/provision` does not change.

Dependencies of the packages do not change: `cmd/duq` calls `internal/provision` and the adapters,
`internal/install` reaches the commands through `Stack`.

## Alternatives

- **One flag, and a variable that tells the command whether a terminal is there.** Refused: a new variable, and the
  command, not its caller, would decide what it asks.
- **`SignedIn` of every adapter becomes the kept fact.** Refused: the `native` adapter keeps a key the provider
  revoked, so an installer on a terminal would never ask for a new one, and the turn's `run the install command on
  the server again` would lead nowhere.
- **A kept mark of a finished Antigravity sign-in.** Refused by the tech lead's decision (`proposal.md`): a new stored
  value that repeats what the CLI keeps.
- **Read the CLI's own token file.** Refused: the file's place and form are the vendor's.
- **Check a credential of the environment with the platform.** Not decided (`proposal.md`).

## Risks

- [A deployment over a credential the platform no longer accepts passes the first question] → the core refuses the
  credential at its start, `docker compose up --wait` fails, and the step `Deploy` is red with the core's error.
- [A deployment over a revoked key of the `native` engine, or a lost Antigravity sign-in, succeeds] → the first turn
  fails with `the engine is signed out; run the install command on the server again.`, as the tech lead decided.
- [An installation without a terminal on a clean machine with `antigravity` starts a signed-out engine] → the same
  turn's error; the sign-in of that runtime needs a terminal in any case.
