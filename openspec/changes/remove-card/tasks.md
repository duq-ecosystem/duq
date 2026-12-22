## 1. The card

- [x] 1.1 `Pipeline: The card of a removal names the server and its address`: the test fails (`connectors_remove` has
  no card); D-1: `removeCard`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 Deploy, and verify on the production installation, in Telegram: `The owner sees what is removed, and no
  text written for the model`
- [ ] 3.2 Archive the change: `openspec-archive-change`
