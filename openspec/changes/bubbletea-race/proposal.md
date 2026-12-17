# Proposal

## Why

About one pipeline run in thirty fails with `WARNING: DATA RACE` in `TestCtrlCInAQuestionInterrupts`
(`internal/install/screen`). The test is correct: it presses Ctrl-C in the engine menu and closes its terminal once the
question returns. The defect is in `charm.land/bubbletea/v2` v2.4.1, the library under `charm.land/huh/v2`: on
`tea.RequestWindowSize`, which huh sends from `Form.Init`, the event loop starts `go p.checkResize()` without
registering the goroutine in the program's handlers, the list `shutdown()` waits for. `Run` can therefore return while
that goroutine still calls `ttyOutput.Fd()`, and the caller's close of the terminal races with it. The upstream default
branch has the same code.

## What Changes

- **The fix, at its source.** The goroutine is registered in the program's handlers the way the library registers the
  goroutine of the init command, so `shutdown()` waits for it. The patch, with a regression test that fails under
  `-race` before it and passes after it, is commit `c25cec3165d004a8df48e9efeafbf2260e5b8e5d` of the branch
  `fix-window-size-check-shutdown` of the fork `github.com/duq-ecosystem/bubbletea`, made from the tag `v2.4.1`, and is
  proposed upstream as https://github.com/charmbracelet/bubbletea/pull/1938.
- **The dependency on the fork.** `go.mod` gains
  `replace charm.land/bubbletea/v2 => github.com/duq-ecosystem/bubbletea/v2 v2.4.2-0.20261217004728-c25cec3165d0`,
  pinned to that commit by its pseudo-version; `go.sum` holds its checksum. The import path stays
  `charm.land/bubbletea/v2`, so no source file and no import rule of `A-3` changes.
- **Its end.** The `replace` directive is removed, and `charm.land/bubbletea/v2` raised to the release, as soon as
  upstream releases a version that contains the fix of pull request 1938.

What is stored: nothing. No table, column, variable or file of an installation changes.

Deliberately absent: a change of `TestCtrlCInAQuestionInterrupts` or of `internal/install/screen`; a retry, a wait or a
skip of the test; a change of `tools/*/go.mod`.
