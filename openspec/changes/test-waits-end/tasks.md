## 1. The test

- [x] 1.1 D-1, D-2: `test/compose/copy_test.go`; seen to fail at once, with the copy's error, when the copy is given
  an image that does not exist, and to pass with the image restored

## 2. Checks

- [x] 2.1 Build, vet, linter, `go test -short -race -count=1 ./...`, the image and
  `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, `openspec validate --all --strict`
