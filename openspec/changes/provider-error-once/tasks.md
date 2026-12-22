## 1. The error

- [x] 1.1 `Pipeline: A provider's error without a message is told by its status`: the test fails (the error holds a
  second line, the decode's); D-1: `do` joins nothing

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
