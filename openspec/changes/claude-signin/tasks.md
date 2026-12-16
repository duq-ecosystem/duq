## 1. Sign-in

- [x] 1.1 `Login` runs the CLI on a pseudo-terminal and reads the token off an emulated screen
- [x] 1.2 Unit tests: a token broken into rows and redrawn by cursor movement; no token; no terminal
- [x] 1.3 `ask` ends on a cancelled context
- [x] 1.4 An exit of the CLI that the adapter asked for writes no log record; unit tests: a closed and a stopped process
  log nothing, a process that exits on its own logs `engine exited`
- [x] 1.5 `duq install` and `duq login` end with 130 and `duq: interrupted` after SIGINT or SIGTERM; e2e test: SIGINT
  at the first question
- [ ] 1.6 Verify on production: a clean install with the engine `claude` ends signed in after the browser step
- [x] 1.7 Verify on production: Ctrl-C at a question ends the installer
- [ ] 1.8 Verify on production: the sign-in shows no log record; an unexpected exit of the CLI is logged
