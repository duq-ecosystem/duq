This change removes branches nothing reaches: its tests are the tests that already pass, kept green at each step.

## 1. The branches

- [x] 1.1 D-1: `Reply` returns nothing; the test of a failing reply goes with the scenario; `Pipeline: The node's
  error of a switch is told to the owner` names the row of the engine command's test (a regression test)
- [x] 1.2 D-2: `link.client` without `tunnel.Ready()`; the contract suite of the nodes port stays green
- [x] 1.3 D-3: `nodes.ErrDisconnected`
- [x] 1.4 D-4: the sender of a press; the draft's second test of emptiness; the comment of `turns.advance`

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
