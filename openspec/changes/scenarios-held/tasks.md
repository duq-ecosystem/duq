## 1. Spec check package

- [x] 1.1 Add `test/specs/specs_test.go` checking all `openspec/specs/*/spec.md` against `*_test.go`, `.golangci.yaml`, and `.github/workflows/ci.yaml`
- [x] 1.2 Add synthetic unit tests covering all 4 held forms, unheld reporting with file and line, and duplicate reporting with both files and lines

## 2. Hold remaining scenarios

- [x] 2.1 Mark or cover all remaining unheld `Pipeline:` scenarios across tests, `.golangci.yaml`, and `.github/workflows/ci.yaml`
- [x] 2.2 Verify `go test -short -race -count=1 ./...`, `golangci-lint run`, and `openspec validate --all --strict` pass
