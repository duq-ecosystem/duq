## 1. The error of a session

- [x] 1.1 `Pipeline: A sign-in names a response past the bound as every method does`: the test fails (the error is
  the SDK's `connection closed: … request body too large`); D-1: `headers.told`, used by `session` and `SignIn`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change after `connector-faults`: `openspec-archive-change`
