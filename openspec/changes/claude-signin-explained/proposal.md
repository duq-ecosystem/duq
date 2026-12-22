## Why

The Claude sign-in is `claude setup-token` on its own screen, then the token it prints, pasted into Duq's field, as
OpenClaw and Hermes do it. The owner keeps this way and names its defect: the installer explains none of it. The CLI
prints a token and ends; nothing says that the token has to be copied, and the field that follows is labelled
`Token the Claude CLI printed above`, which does not say to paste. An owner who does not know the way is left with a
field and no token in the clipboard, under a screen that may already have scrolled.

## What Changes

- Before a runtime's own sign-in starts, Duq's sign-in screen shows the steps of that sign-in, numbered, under the
  heading `The steps of this sign-in:`, and an empty line. The steps are a declaration of the engine adapter, shown
  for every adapter that declares them; `cmd/duq` and the screen name no adapter.
- The Claude adapter declares five steps: open the CLI's link and sign in; paste the code the browser shows into the
  CLI; the CLI prints a token that starts with `sk-ant-oat01-`; select the whole token, every row of it, and copy it;
  Duq asks for the token right after, paste it there.
- The Antigravity adapter declares three steps: open the CLI's link and sign in; paste the authorization code the
  page gives into the CLI; Duq checks the sign-in right after. They are stated from what the runtime's screen is known
  to ask: `test/integration` reads a link of `accounts.google.com` and the question `Paste the authorization code` off
  the installed CLI, and the production installation was signed in this way.
- The question of the Claude token is `Paste the token the Claude CLI printed above`.

Nothing else of a sign-in changes: Duq reads nothing of a runtime's screen and types nothing into it, the Claude
token is still taken without its white space, and its prefix and length are still checked before the CLI is asked.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `signin-native-screens`: the steps of a runtime's own sign-in are shown on Duq's screen before it runs.
- `engine-claude`: the Claude adapter declares the steps of its sign-in, and its question tells to paste the token.

## Requirements of open changes this change builds on

None. No open change modifies `A runtime's own sign-in runs on its own screen`, `The Claude token is asked in Duq's
field` or `The Claude token is read whole`; the deltas of `pipeline-trust` and `runtime-contract` for `engine-claude`
touch other requirements.

## Impact

Code: `internal/engine/adapter` (the field `RuntimeSignInSteps` of `Adapter`), `internal/engine/claude` and
`internal/engine/antigravity` (the declaration, in `signin.go`; the Claude question), `internal/install/screen` (the
method `Steps` of the sign-in screens), `cmd/duq/login.go` (shows the steps before `RuntimeSignIn`). Documents: the
rows of `internal/engine/adapter`, `internal/engine/claude` and `internal/install/screen` in `AGENTS.md`.

Stored: nothing. No table, no secret, no file and no variable is added. Dependencies: none.

Deliberately absent:

- Nothing read off the CLI's screen and nothing typed into it: the token is not taken for the owner.
- No step shown after the CLI has ended: what follows it is Duq's question alone, which now tells to paste.
- No wrapping of a step by Duq: each step is a line shorter than 80 columns, and a narrower terminal wraps it itself.
- No steps for an engine without a runtime's own sign-in (`native`): its question is its whole sign-in.
- No pause or key press between the steps and the runtime's screen.
