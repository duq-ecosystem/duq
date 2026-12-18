## Why

The test of `0.0.0.2` from clean installations on the production server found three defects:

1. The sign-in of the engine `claude` shows the long-lived subscription token in clear text on the owner's terminal:
   the installer passes everything `claude setup-token` prints through to the terminal, and the CLI prints the token
   on its last screen. The token stays in the terminal's scrollback.
2. A turn that fails because the service of the engine's runtime is down sends the owner the raw transport error:
   `Turn failed: rpc error: code = Unavailable desc = connection error: … lookup engine … no such host`. The client of
   the engine port over gRPC returns the transport's error, the port names no error for an engine that cannot be
   reached, and the core sends the owner the text of the error.
3. A run of the install command on an existing installation, which asks nothing and pairs no one, closes with
   `It has written to you in Telegram.`, although Duq writes nothing then: the installer prints the channel's closing
   line on every run.

## What Changes

- The sign-in of `claude` passes the CLI's output to the owner's terminal until the beginning of the token appears on the CLI's screen;
  from then on only the control sequences of the output reach the terminal, its text does not. The token is read off
  the CLI's screen while the CLI runs: the CLI 2.1.352 clears it before it exits.
- The engine port names the error of an engine that cannot be reached: `the engine is not reachable.`. The client of
  the engine over gRPC returns it for gRPC's `Unavailable`; the owner receives
  `Turn failed: the engine is not reachable.`
- The installer prints the channel's closing line only when the run has paired the owner.
- Switching an installation back to an engine without a runtime removes the runtime's service: it was left running,
  because Docker Compose does not stop a service whose profile is no longer active.
- The version is raised to `0.0.0.3`.

## What is stored

Nothing new. No table, column, event type, variable or migration.

## What is deliberately absent

- No masking of the token inside text the terminal already received: no part of the output after the token appears
  is shown, so nothing is masked.
- No log line of the transport error behind `the engine is not reachable.`; the state of the service is read with
  Docker.
- No other gRPC status is named: only `Unavailable` is an engine that cannot be reached.
- No new closing line for a run that pairs no one: it closes with `Duq is installed.` only.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `engine-claude`: the sign-in shows no token.
- `telegram-text-turn`: a turn on an engine that cannot be reached names that.
- `channel-choice`: the closing line only after a pairing.
- `install`: an engine without a runtime leaves no runtime's service.

## Impact

- `internal/engine/claude/signin.go`, `internal/engine/engine.go`, `internal/engine/remote/remote.go`,
  `internal/install/install.go`, `internal/install/pair.go`.
- `internal/version/VERSION`, `internal/version/notes/0.0.0.3.md`, `docs/capabilities.md`.
