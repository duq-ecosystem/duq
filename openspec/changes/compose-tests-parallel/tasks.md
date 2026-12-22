## 1. The tests

- [x] 1.1 D-1: `t.Parallel()` in the five tests, the suppressions removed

## 2. Checks

- [x] 2.1 The linter; the image and `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, the
  package `test/compose` three times in a row; `openspec validate --all --strict`
