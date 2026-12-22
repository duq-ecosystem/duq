`deploy/compose.yaml` has no unit test (`AGENTS.md`): the scenario is shown by `test/compose`, whose installer tests
start each on a fresh volume, and by the measurement of the proposal, before and after.

## 1. The health check

- [x] 1.1 Measure the defect: fresh stacks of `deploy/compose.yaml`, `up -d --wait postgres`, one TCP probe right
  after it; 4 of 40 refused
- [x] 1.2 D-1: the health check of `postgres` asks over TCP; the same measurement: 0 of 80 refused

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 Deploy; the pipeline's runs of `test/compose` show the scenario
  `Pipeline: The installer on a fresh machine never meets a database that refuses`
- [ ] 3.2 Archive the change: `openspec-archive-change`
