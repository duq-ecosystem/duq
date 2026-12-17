## 1. The Claude code

- [x] 1.1 Unit tests: the code is typed without Enter, and with no output after it the limit ends the outcome; once the
      CLI draws after the code, Enter is typed and the recorded refusal is a refusal
- [x] 1.2 `internal/engine/claude`: `outcome` types the code, waits for the CLI's output, then types Enter, within one
      limit; `wait` takes the limit's channel (D-1); the workaround comment
- [x] 1.3 Contract test: the installed CLI refuses a made-up code (D-4)

## 2. The limit errors

- [x] 2.1 Unit tests: the outcome limit error carries the masked screen; a token is masked
- [x] 2.2 `internal/engine/claude`: `shownScreen` and both limit errors (D-2)

## 3. Progress

- [x] 3.1 Unit tests: styled `Check` shows `✓ Signed in` and `✗ Checking the answer`; plain prints `Signed in`; the
      native sign-in checks the key inside `Check`
- [x] 3.2 `engine.Dialogue.Check`, `screen.SignIn.Check`, styled and plain; `claude`, `antigravity`, `native` run their
      outcome inside it (D-3)

## 4. Checks

- [x] 4.1 Build, lint, Buf, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 4.2 Pull request, merged by rebase when `ci` and `environment` of its commit are green

## 5. Production (by the owner)

- [x] 5.1 The submission of the pasted code cancelled by `signin-native-screens`, which has the owner type the code into
      the CLI; the rest verified. A clean install with the engine `claude`: the pasted code is submitted, `Checking the
      answer` turns, then `✓ Signed in`, and the command ends with `Duq is installed.`
