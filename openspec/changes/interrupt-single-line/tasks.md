## 1. One line

- [x] 1.1 Unit test on a pseudo-terminal: Ctrl-C after `sk-` at the key question ends the line
- [x] 1.2 Unit test on a pseudo-terminal: a line written after Ctrl-C in the styled wait is a row of its own
- [x] 1.3 `test/compose`: Ctrl-C at the key question of `duq install` on a pseudo-terminal: 130, one row
  `duq: interrupted`
- [x] 1.4 `internal/engine/native`: the line end of D-2
- [x] 1.5 `internal/install`: `ErrDialogueInterrupted`; `cmd/duq`: `errInterruptedShown` (D-1)

## 2. Verification

- [x] 2.1 Build, lint, image, tests, OpenSpec validation, gitleaks
- [x] 2.2 On the production server, on a terminal: the install command waiting with `Waiting for you in Telegram`,
  Ctrl-C: one line `duq: interrupted`, status 130, no owner stored
- [x] 2.3 On the production server, on a terminal: the install command with the engine `native` without a key, Ctrl-C
  at the key question: one line `duq: interrupted` on a line of its own, status 130
- [ ] 2.4 On the production server, on a terminal: `duq pair` and `duq login` (engine `native`, no key) run alone,
  Ctrl-C in their dialogue: one line `duq: interrupted` on a line of its own, status 130
