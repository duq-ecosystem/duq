## Why

A defect met on the production installation, version 0.3.5.0. The requirement in force, `engine-claude`, scenario
`An abandoned Claude sign-in keeps nothing`: Ctrl-C at the CLI's field of the code ends the install command with the
status 130 and `duq: interrupted`. Observed: the terminal showed `duq: the Claude sign-in failed: exit status 130`,
then `duq: docker compose … run --rm -e TERM engine login: exit status 1`, and the install command ended with the
status 1. No `credential` was kept, as required.

The root cause: an interruption was known to `duq` by two signs only, both read in `forOwner` (`cmd/duq/main.go`),
the one place of an interrupt: a signal that arrived, and `install.ErrInterrupted` of a question on Duq's screen. A
runtime's own sign-in is a third way the owner stops a command, and nothing read it: `claude setup-token` puts the
terminal into raw mode, reads the byte of Ctrl-C itself and exits with 130, so no signal reaches `duq login`, and
`process.SignIn` returns the CLI's exit as the failure of the sign-in. `duq login` therefore ended with 1, and the
installer, which reads the status 130 of a dialogue in the container as an interruption (`compose.ended`,
`install.ErrDialogueInterrupted`), rightly took the 1 as a failure. The installer's side has no defect.

The sign-in of the Antigravity CLI goes through the same `process.SignIn` and the same `forOwner`
(`signin-native-screens`, `Ctrl-C ends the Antigravity sign-in`), so it is the same path and the same fix.

## What Changes

- `forOwner` reads the third sign: a command that waits for the owner and fails with the error of a program that
  the owner's Ctrl-C ended ends as an interrupt. Such a program exited with the status of an interrupt, 130
  (`programs.StatusInterrupted`), or was ended by `SIGINT`. `duq login` then ends with 130 and `duq: interrupted`,
  and the installer, unchanged, ends with 130 and no line of its own.
- The same sign ends a race at a step of the installer: the terminal's `SIGINT` could end `docker compose` and the
  step return its error before the signal was known to `duq`, which then ended with 1 (`install`,
  `An interrupt ends the installer at a question`). See the design, D-1.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: the requirement `The table of commands is the one place of an interrupt` names the third sign of an
  interrupt, with its scenario. The requirements of `engine-claude`, `signin-native-screens`, `signin-terminal`,
  `install` and `owner-identity` on `duq: interrupted` agree with one another and are not changed: the command in
  the container prints the line, the installer adds none.

## Impact

Code: `cmd/duq/main.go` (`forOwner`). `internal/engine/process`, the engine adapters, `internal/provision`,
`internal/install` and `internal/install/compose` are not touched.

Stored: nothing changes.

Dependencies: none added, none removed.

Deliberately absent:

- No error of an interruption in `internal/engine/process` or in an adapter: the exit status of the runtime, which
  `process.SignIn` already returns wrapped, is the fact, and the table reads it.
- No change of how many times the Claude CLI wants Ctrl-C pressed: its screen is its own.
