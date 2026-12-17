## 1. The port

- [x] 1.1 `engine.Dialogue` without `Link`, `engine.Terminal`, `Adapter.Login` with the terminal, `Config` without the
      sign-in limits (D-3); `native.Login` takes the terminal
- [x] 1.2 `screen.SignIn` without `Link`; the test of the sign-in's link and the sign-in's flow of the wrapping test
      removed

## 2. Claude

- [x] 2.1 Unit tests: without a terminal the sign-in fails at once; `printedToken` on a narrow screen and on a screen
      without a token
- [x] 2.2 `claude.Login`: `setup-token` on a pseudo-terminal of the owner's size, passed through, the token read off
      the final screen, checked inside `Check` (D-1); the rest of `signin.go`, its tests and `testdata/` removed
- [x] 2.3 Contract test: the installed CLI draws its link on the owner's terminal through `Login` (D-4)

## 3. Antigravity

- [x] 3.1 `antigravity.Login`: `agy login --no-browser` on the owner's streams, the status decides (D-2); the rest of
      `signin.go`, `signin_test.go` and `testdata/` removed
- [x] 3.2 Contract test: the installed CLI's link and refusal of a made-up code on the owner's terminal through
      `Login`, signed out after (D-4)

## 4. The limits

- [x] 4.1 e2e: `duq login` starts without the limits; the two tests of the limits removed
- [x] 4.2 `duq login` without `signInConfig`, with the owner's terminal; the limits removed from `.env.example` and
      `compose.yaml`

## 5. Documents

- [x] 5.1 `AGENTS.md` rows of `internal/engine`, `claude`, `antigravity`; `docs/capabilities.md` row
      `signin-native-screens`

## 6. Checks

- [x] 6.1 Build, lint, Buf, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [ ] 6.2 Pull request, merged by rebase when `ci` (and `environment`, if it runs) of its commit is green

## 7. Production (by the owner)

- [ ] 7.1 A clean install with the engine `claude`: the CLI's own screen, its link and field; the code entered into the
      CLI; `Checking the answer`, `✓ Signed in`, `Duq is installed.`
- [ ] 7.2 The same with the engine `antigravity`, and Ctrl-C at the CLI's question ends the command with 130
- [ ] 7.3 `.env` of the production server holds neither sign-in limit after the install command
