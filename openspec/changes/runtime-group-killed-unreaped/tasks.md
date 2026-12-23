The change alters nothing the owner observes. It is archived after `runtime-contract`, whose delta holds the text of
the requirement this one modifies.

## 1. The order

- [x] 1.1 `killGroup` tolerates no `ESRCH`: the tests of `test/integration` whose runtime exits by itself fail with
  `no such process`, the defect shown
- [x] 1.2 The wait of `Start` waits for the exit uncollected (`exited`), kills the group, then collects (D-1); a test
  of a runtime killed at its exit, 500 times
- [x] 1.3 `Process.Kill` kills the leader by `killLeader`; `killGroup`, the guard on `exited` and its unit test
  deleted (D-2)
- [x] 1.4 `.golangci.yaml`: `internal/engine/process` may import `golang.org/x/sys/unix`

## 2. Checks

- [x] 2.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`, the tests of
  `test/integration` of a started runtime, `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change after `runtime-contract`: `openspec-archive-change`
