A refactoring: every test that passed before passes after.

## 1. The variables of .env

- [x] 1.1 `resolve` decides once what the installation has of each variable; `newConfiguration`,
  `configuration.current` and the fields `existing`, `env` and `found` are deleted (D-1)
- [x] 1.2 `configuration.variables` and `envText`; `configure` returns the map it wrote from, and
  `configuration.text` is deleted (D-2)

## 2. The checks

- [x] 2.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...` and
  `openspec validate --all --strict` pass

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`
