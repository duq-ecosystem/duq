## 1. Tests

- [ ] 1.1 `journaltest`, `inboxtest`, `identitytest`, each with the tests of the behaviour D-2 names
- [ ] 1.2 The tests of `internal/agent` on those packages, without a container, each in parallel
- [ ] 1.3 Unit tests of `cmd/duq` and `cmd/duq-node` for every scenario of `test/e2e` whose subject is logic of the
      program (D-3, D-4)
- [ ] 1.4 Every remaining test brought under D-1: no `os/exec`, no listener, no sleep, no machine environment;
      `t.Parallel()` in each

## 2. Code

- [ ] 2.1 `cmd/duq`, `cmd/duq-node`: the function `main` calls (D-3)
- [ ] 2.2 Removal of `test/e2e`, `test/compose`, the identity adapter's test, the contract tests that install a
      runtime, and `testcontainers-go` from `go.mod`, `build/ci/Dockerfile` and `environment.yaml` (D-4, D-5)
- [ ] 2.3 `.github/workflows/ci.yaml`: the step `Tests` (D-5)
- [ ] 2.4 `.golangci.yaml`: a `<port>test` package is imported by tests only; `os/exec` and `time.Sleep` are
      forbidden in test files (`forbidigo`)
- [ ] 2.5 The spec delta: every retitled scenario as a MODIFIED requirement (D-4)
- [ ] 2.6 `AGENTS.md` (the rule, the cycle, the command, the table rows of the removed directories),
      `docs/architecture.md` (`A-14`), `docs/capabilities.md`

## 3. Checks

- [ ] 3.1 `go test -race -count=1 ./...` green on a machine without Docker; build, lint, govulncheck, gitleaks,
      `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production

- [ ] 4.1 `Pipeline: The tests need only the Go toolchain` and `Pipeline: The tests step is short` on the pipeline
      run of the merge
- [ ] 4.2 The retitled scenarios, on the deployment of this change
