## 1. The token question

- [x] 1.1 Test `Pipeline: The token question keeps a token the CLI accepts` red, then `Login` of `claude` asks and keeps
- [x] 1.2 Test `Pipeline: A refused token is shown and asked again without the CLI's sign-in` red, then the refusal
- [x] 1.3 The adapter port's `RuntimeSignIn`; `claude`, `antigravity`, `native` and `cmd/duq` `login` on it
- [x] 1.4 Delete the reading of the CLI's screen, its tests, `test/integration/terminal_test.go`; `go mod tidy`
- [x] 1.5 `AGENTS.md`, `README.md`

## 2. Checks

- [x] 2.1 Build, vet, linter, unit tests, govulncheck, the image, `test/integration`, `test/compose`,
  `openspec validate --all --strict`; the count of lines before and after

## 3. Production

- [ ] 3.1 Deploy and verify every scenario of the delta that is not `Pipeline:` on the production installation
