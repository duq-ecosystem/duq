## 1. The gate

- [x] 1.1 `Pipeline: An approved call passes the gate as every call does`: the test of the gate; D-1: `passing`,
  `call` with the decision, `ForTurn` and `ExecuteApproved` over it
- [x] 1.2 The tests of the gate, of the agent's approvals and of the composition root stay green (regression tests)

## 2. Checks

- [x] 2.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
