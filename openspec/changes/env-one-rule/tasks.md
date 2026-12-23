A refactoring: every test that passed before passes after.

## 1. The rule

- [x] 1.1 `deploy.Variables` and `deploy.Env`, the installer's `parseEnv`, `variable` and `envText` moved; the
  installer calls them
- [x] 1.2 The tests of `internal/install`, `test/compose` and `test/integration` call them, and their own parsers go

## 2. The checks

- [x] 2.1 `AGENTS.md`: the row of `deploy`
- [x] 2.2 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...` and
  `openspec validate --all --strict` pass
- [ ] 2.3 The job `check` of the pull request, which runs `test/compose` and `test/integration`, is green

## 3. The archive

- [ ] 3.1 Archive the change: `openspec-archive-change`, after `install-script-whole`
