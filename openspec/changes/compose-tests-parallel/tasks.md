## 1. The tests

- [x] 1.1 D-1: `t.Parallel()` in the five tests, the suppressions removed
- [x] 1.2 D-2: the copy test passes without the image on the machine; seen failing in the merge queue with
  `the daemon answered docker create with the status 404 and no container`

## 2. Checks

- [x] 2.1 The linter; the image and `go test -race -count=1 -p 1 ./test/integration/... ./test/compose/...`, the
  package `test/compose` three times in a row; `openspec validate --all --strict`
