## 1. The key

- [x] 1.1 `Pipeline: A key of several words is kept whole`: the test fails (the call is answered with the usage and
  nothing is kept); `keepKey` takes every word after the name for the key
- [x] 1.2 `Pipeline: An unknown form gets the usage`: the test asks `/key` and `/key srv`; regression after 1.1

## 2. The checks

- [x] 2.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...` and
  `openspec validate --all --strict` pass
- [x] 2.2 The jobs `check`, `image` and `analysis` of the pull request 326 are green

## 3. Production

- [x] 3.1 `A key with a space is given`: verified on the production installation

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`, after `commands-are-inputs` and `tools-live-in-memory`
