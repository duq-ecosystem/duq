## Why

`signin-terminal` ended `duq login`, and with it the install command, when the runtime or the provider refused the code
or the key. The owner decided that a refused key or code is asked again on the spot, for every engine alike: the
installer does not end.

## What Changes

- **Engine port.** `engine.Refusal` marks the error of an attempt whose code or key was refused. `native` returns it for
  a refused key (`the provider refused this key`), `claude` and `antigravity` for a refused code, named with the CLI's
  text. Every other failure stays what it was.
- **The sign-in screen.** `screen.SignIn` gains `Refused(ctx, text)`: the text after a red cross on a line of its own on
  a terminal, a plain line without one.
- **`duq login`.** It runs attempts until one is not refused. After a refusal it shows its text and starts a new
  attempt through the same `Link` and `Ask`: `native` asks for the key again; `claude` and `antigravity` start their
  CLI again and show its new link, the refused code being spent. No limit on the number of attempts; each attempt has
  the time limits of the sign-in (`DUQ_ENGINE_SIGNIN_LINK_TIMEOUT`, `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`). Ctrl-C ends
  it with `duq: interrupted`; any other failure ends it as before.

## What is stored

Nothing new: a refused attempt keeps nothing, as before.

## Deliberately absent

- A limit on the number of attempts.
- A retry of a failure that is not a refusal (no link within its limit, a CLI that failed, a database error).
- A refusal of the Claude token after an accepted code (`authentication_failed`): it stays a failure that ends the
  sign-in.

## Capabilities

### New Capabilities

- `signin-retry`: a refused attempt of a sign-in is shown and a new one starts.

### Modified Capabilities

- `signin-terminal`: a refused attempt no longer ends `duq login`.
- `engine-native`: a refused key is asked again.
- `engine-claude`: a refused code starts a new attempt.

## Impact

`internal/engine` (the port and the three adapters), `internal/install/screen`, `cmd/duq/login.go`. The change is
archived after `signin-terminal`.
