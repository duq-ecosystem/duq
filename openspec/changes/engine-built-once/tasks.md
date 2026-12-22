The change alters no behaviour: it is a refactoring with the existing tests of `cmd/duq` green before and after.

## 1. The engine

- [x] 1.1 `readEngine` and `namedEngine`; `engineAdapter` and the field `EngineName` of `config` deleted (D-1)
- [x] 1.2 `engineConfig` reads the seconds of a step with the place; `NamedRuntimeConfig` and `serveConfig` deleted
  (D-2)
- [x] 1.3 `readCoreEngine`, `serveEngine` and `configuredEngine` call both and add what is their own (D-1)

## 2. The forwarding

- [x] 2.1 `addresses` deleted (D-3)

## 3. Checks

- [x] 3.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 4. The archive

- [ ] 4.1 Archive the change: `openspec-archive-change`
