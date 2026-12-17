## 1. Tests

- [x] 1.1 `TestALineWithTheDuckSendsTheTerminalNoQuery` (D-4); it fails on the step, the wait and the check before the
      change
- [x] 1.2 The unit tests of an interrupted step and wait cancel the context (D-4)
- [x] 1.3 `TestCtrlCAtTheDatabaseStepOfTheInstallerEndsIt` in `test/compose` (D-4)

## 2. Code

- [x] 2.1 `spin` runs its program with `tea.WithInput(nil)` and `tea.WithoutSignalHandler()`, without
      `tea.WithContext`; the line is cleared when its result comes after the cancellation; the key `ctrl+c` of the
      model removed (D-2)
- [x] 2.2 `cmd/duq/pair.go`: the mapping of `screen.ErrInterrupted` after the wait removed (D-2)
- [x] 2.3 `docs/capabilities.md`: the row of `stray-terminal-reply`

## 3. Checks

- [x] 3.1 The local reproduction with a delayed link: no stray text at 520 and 700 ms
- [x] 3.2 Build, lint, Buf, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [ ] 3.3 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production

- [ ] 4.1 `A second install shows the sign-in screen without a stray reply`
- [ ] 4.2 `Ctrl-C at a step ends the installer`
