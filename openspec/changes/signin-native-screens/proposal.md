## Why

The changes `claude-signin-link`, `signin-time-limit`, `signin-terminal`, `signin-retry` and `signin-outcome` moved the
sign-in of the engines `claude` and `antigravity` onto Duq's own screen: the adapter ran the CLI on a pseudo-terminal
the owner did not see, read its link off that screen, drew the link and a field of the code itself, and typed the
owner's code into the CLI. The trouble that started it was the owner's terminal, not the CLI's screen, and the move
broke the entry of the code (`signin-outcome`). The owner decided: the sign-in of `claude` and `antigravity` happens on
the native screens of their CLIs, shown as they are on the owner's terminal. Duq does not read the CLI's screen to find
a link, does not redraw the link or a field of the code, and does not type the code into the CLI; the owner reads the
CLI's own link and types the code into the CLI. The same holds for every adapter whose runtime has a sign-in of its
own. The pairing's link and the native engine's key question stay on Duq's screen as they are.

## What Changes

- **Claude: `setup-token` on the owner's terminal.** `duq login` with the engine `claude` runs `claude setup-token` on
  a pseudo-terminal of the size of the owner's terminal, passes what the owner types to it and what it draws to the
  owner's terminal, and, once it has exited, reads the token off the screen it left, checks it and keeps it in the table
  `credentials`, as before `claude-signin-link`. Without a terminal it fails at once with
  `the Claude sign-in needs a terminal`.
- **Antigravity: `agy login --no-browser` on the owner's terminal.** `duq login` with the engine `antigravity` runs
  `agy login --no-browser` with the owner's terminal as its standard input, output and error, reads nothing of what it
  shows, and decides the outcome by the exit status of `agy login --status`.
- **The port.** `engine.Dialogue` keeps `Ask` and `Check`, which the native key question and the checks use; `Link` is
  removed. `Adapter.Login` gets the owner's terminal, `engine.Terminal`. `engine.Refusal` stays, for a key the provider
  refuses.
- **Removed.** The reading of a link and of a refusal off a CLI's screen, the typing of the code and of Enter, the
  masked screen in an error, both time limits of a sign-in, the recorded screens of a link and of a refusal, and the
  tests of all of these. A code a CLI refuses, and its new entry, are the CLI's own business on its own screen; Duq no
  longer starts a new attempt for it.
- **Time limits.** `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT` and `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT` lose their only user, the
  sign-in that read a CLI's screen. Both are removed from `deploy/.env.example`, `deploy/compose.yaml` and the
  configuration of `duq login`; the next run of the install command drops them from an existing `.env`, as it drops
  every variable `.env.example` does not have.
- **The pipeline.** The tests of each installed CLI run the adapter's `Login` with a pseudo-terminal as the owner's
  terminal and require the CLI's own sign-in on it: for `claude` its claude.ai authorization link; for `antigravity` its
  Google authorization link, and, for a made-up code typed there, the CLI's own refusal on that terminal and a failed
  sign-in with the CLI still signed out.

## What is stored

Nothing new. The Claude token stays in the table `credentials` (one row per engine, what a sign-in hands to Duq); the
Antigravity CLI keeps its sign-in in its own files in the engine's directory, as before.

## Deliberately absent

- Any reading of a CLI's screen but the Claude token after the CLI has exited (design D-1 says why it cannot go).
- Any time limit of a sign-in: the CLI waits for the owner on its own screen, and `duq login` waits for the CLI to
  exit.
- A new attempt of Duq's own after a CLI refused a code: the CLI shows its refusal on its screen and either asks again
  or exits; an exit without a sign-in ends `duq login` with its error.
- A hint of Duq's above a CLI's sign-in (removed by `signin-terminal`, not brought back).
- Handling of a change of the owner's terminal size during the Claude sign-in: the pseudo-terminal keeps the size it
  started with, as before `claude-signin-link`.
- A change of the Claude sign-in to `claude auth login`: reported to the owner as a question, not part of this change.

## Order of archiving

The requirements this change modifies and removes are added by the unarchived changes `claude-signin-link`,
`signin-time-limit`, `signin-terminal`, `signin-retry`, `signin-outcome` and `link-buttons`. This change is archived
after them. Their open tasks of production checks of Duq's own sign-in link, field, time limits and code retry are void:
what they would check no longer exists.

## Capabilities

### New Capabilities

- `signin-native-screens`: the sign-in of an engine whose runtime has one of its own runs on the runtime's own screen,
  on the owner's terminal, and `duq login` has no time limits.

### Modified Capabilities

- `engine-claude`: the Claude sign-in runs `setup-token` on the owner's terminal; Duq's link, field, Ctrl-C handling and
  time limits of it are removed; the pipeline's check of the installed CLI changes.
- `signin-terminal`: only the native engine is asked on Duq's screen; only the pairing shows a link through `Link`; the
  Antigravity screen reading is removed.
- `signin-retry`: a new attempt follows only a key the provider refused.
- `link-buttons`: the buttons are the pairing's link's only; its scenario of the Claude sign-in link becomes one of the
  pairing link.
- `signin-outcome`: the typing of the Claude code and the masked screen are removed; the check runs after a CLI's own
  sign-in has ended.

## Impact

- `internal/engine`: `Dialogue` without `Link`; `Terminal`; `Login` takes it; `Config` without the sign-in limits.
- `internal/engine/claude`: `signin.go` reduced to `setup-token` on the owner's terminal and the reading of the token;
  its tests and testdata of the link and the refusal removed; the contract test rewritten.
- `internal/engine/antigravity`: `signin.go` reduced to `agy login --no-browser` on the owner's terminal and the status;
  its unit tests and testdata removed; the contract test rewritten.
- `internal/engine/native`: `Login` takes the terminal and does not use it.
- `cmd/duq`: `duq login` without the limits, with the owner's terminal.
- `internal/install/screen`: `SignIn` without `Link`; the tests of the sign-in's link removed.
- `internal/install`: a comment.
- `deploy/.env.example`, `deploy/compose.yaml`: the two limits removed.
- `test/e2e`: the tests of the two limits removed.
- `AGENTS.md`, `docs/capabilities.md`, `.golangci.yaml` (the imports allowed to the two adapters).
- Libraries: none new; `github.com/vito/midterm` (the screen the token is read off) and `github.com/creack/pty` stay.
