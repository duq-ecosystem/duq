## 1. Ctrl-C at the key question

- [x] 1.1 Unit test on a pseudo-terminal: Ctrl-C after typing at `API key of the model provider:` makes `Login`
  return `engine.ErrInterrupted` and leaves the terminal with echo, line editing and signals
- [x] 1.2 `internal/engine`: `ErrInterrupted`
- [x] 1.3 `internal/engine/native`: the keyboard reader of D-1
- [x] 1.4 `cmd/duq`: `login` maps `engine.ErrInterrupted` to `duq: interrupted` and 130

## 2. Verification

- [x] 2.1 Build, lint, image, tests, OpenSpec validation, gitleaks
- [x] 2.2 On the production server, on a terminal: `duq login` with the engine `native` without a key, Ctrl-C at the
  key question: exit status 130, `duq: interrupted`, the terminal restored, `duq login --status` exits with 1
- [ ] 2.3 On the production server, on a terminal: the install command with the engine `native` without a key,
  Ctrl-C at the key question: `duq: interrupted`, status 130
- [ ] 2.4 On the production server: one first install with a new bot token makes one `getMe` in the installer, one
  in the `duq pair` container and one at the core's start; a refused token answered once more adds one call
