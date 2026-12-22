## 1. One rule each

- [x] 1.1 `adapter.Secret.Login`: the tests of an attempt (asked, refused by its form, refused by its check, failed,
  kept) fail for the missing type, then pass; `claude.(*Engine).login` and `native.Login` run through it
- [x] 1.2 `adapter.Config.KeptSecret`: its test fails for the missing method, then passes; `claude.(*Engine).Step` and
  `native.(*Engine).step` read through it; `claude.(*Engine).token` is deleted
- [x] 1.3 `process.SignIn`: `claude.RuntimeSignIn` and `antigravity.RuntimeSignIn` run through it; the integration
  tests of the two sign-ins on a pseudo-terminal verify it in the pipeline

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`
