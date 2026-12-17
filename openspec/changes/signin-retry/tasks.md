## 1. Refusal

- [x] 1.1 `engine.Refusal`; `native`, `claude` and `antigravity` return it for a refused key or code, with tests of the
      recorded refusals
- [x] 1.2 `screen.SignIn.Refused`, styled and plain, with tests
- [x] 1.3 `duq login` runs attempts until one is not refused, with tests

## 2. Checks

- [x] 2.1 Build, lint, Buf, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 2.2 Pull request, merged by rebase when `ci` and `environment` of its commit are green

## 3. Production (by the owner)

- [x] 3.1 The refused Claude code cancelled by `signin-native-screens`, which leaves a refused code to the CLI's own
      screen; the rest verified. A refused native key and a refused Claude code are shown and asked again, and the
      install command ends with `Duq is installed.`
