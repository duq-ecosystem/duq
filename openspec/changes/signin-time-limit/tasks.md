## 1. Adapter

- [x] 1.1 Unit test with the fake `after` on the recorded output of the CLI 2.1.351: the link limit passing fails with
  the link error naming the version and 30 seconds; the limit given is the configured one; a link within the limit is
  taken
- [x] 1.2 Unit test: the outcome limit passing on the screen with the link fails with the outcome error naming the
  version and 120 seconds
- [x] 1.3 Unit test: output without the banner names `the Claude CLI` without a version
- [x] 1.4 `internal/engine`: `Config.SignInLinkTimeout`, `Config.SignInOutcomeTimeout`
- [x] 1.5 `internal/engine/claude`: `after`, the limit in `wait`, the errors of `link` and `token`, the version (D-2,
  D-4)
- [x] 1.6 `internal/engine/claude/signin.go`: the one place of the CLI's screen (D-5): the token pattern moved from
  `claude.go`, `begin`, the workaround comment; the sign-in tests moved from `process_test.go`
- [x] 1.7 Contract test against the CLI the vendor's installer gives (D-6); `curl` in `build/ci/Dockerfile`; the test
  command's needs in `AGENTS.md`

## 2. Configuration

- [x] 2.1 End-to-end test: `duq login` without `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT`, and with
  `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT=0`, exits with 1 and an error naming the variable
- [x] 2.2 `cmd/duq`: `signInConfig` read by `Login` (D-3)
- [x] 2.3 `deploy/.env.example` and `deploy/compose.yaml`: the two variables

## 3. Checks

- [x] 3.1 Build, lint, image, tests, OpenSpec validation, govulncheck, gitleaks

## 4. Production verification

- [x] 4.1 Cancelled by `signin-native-screens`, which removed the time limits and Duq's code field of the Claude
  sign-in: after the deploy, the `.env` of the production server holds `DUQ_ENGINE_SIGNIN_LINK_TIMEOUT=30` and
  `DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT=120`
- [x] 4.2 Cancelled by `signin-native-screens`, which removed the time limits and Duq's code field of the Claude
  sign-in: with the engine `claude` signed out and the default limits, a made-up code ends the install with `the Claude
  CLI refused the code: …`, not with a limit's error: the refusal text of the installed CLI is still read
- [x] 4.3 Cancelled by `signin-native-screens`, which removed the time limits and Duq's code field of the Claude
  sign-in: with the engine `claude` signed out, the owner waits at the code field for more than three minutes, then
  pastes the code: the install ends with `Duq is installed.`, and the owner's next message is answered
