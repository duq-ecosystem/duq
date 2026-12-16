## 1. Screen

- [x] 1.1 Unit tests of the plain screen: the exact lines of `Ask` (refused once), `Choose` (`7`, then `2`), `Step`
  (output passed through) and `Done`; a cancelled wait for an answer
- [x] 1.2 Unit tests of the styled screen on a pseudo-terminal read with midterm: arrow-down and Enter choose the second
  option; a refused answer shows the problem under the field and the next answer is taken; a failing step shows `✗`
  and its output; a succeeding step shows the duck, then `✓`, never its output; Ctrl-C in a question and in a step
  returns `ErrInterrupted`
- [x] 1.3 `internal/install/screen`: `Screen`, `For`, the plain and the styled implementations; the dependencies of
  D-1; `.golangci.yaml` rule for the package and denials elsewhere

## 2. Installer

- [x] 2.1 `engine.Setup.Description` and the three adapters' descriptions
- [x] 2.2 `internal/install` asks, chooses, runs its steps and closes through the screen; `--progress quiet` for the
  pairing and the sign-in; `-T` for the status commands
- [x] 2.3 `cmd/duq`: `install` chooses the screen and maps `ErrInterrupted`; `pair` prints
  `Open this link in Telegram: <link>`
- [x] 2.4 End-to-end test: `duq install` on a pseudo-terminal shows the wordmark and the token field; Ctrl-C ends it
  with 130 and `duq: interrupted`

## 3. Script and documents

- [x] 3.1 `install.sh`: `docker pull --quiet` and `docker cp --quiet`, nothing of its own on success
- [x] 3.2 `README.md` pairing text; `AGENTS.md` row of `internal/install/screen`; `A-3`; `docs/capabilities.md` row

## 4. Verification

- [ ] 4.1 Build, lint, govulncheck, image, tests, OpenSpec validation, gitleaks
- [ ] 4.2 On the production server, on a terminal: the install command shows the styled dialogue of the scenario
  `Install on a terminal shows the styled dialogue`
- [ ] 4.3 Archive after `owner-identity` and `claude-signin`
