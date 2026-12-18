## 1. Tests

- [ ] 1.1 `journaltest`, `inboxtest`, `identitytest`: the in-memory implementation and the contract suite, run
      against it (D-3)
- [ ] 1.2 The tests of `internal/agent` on those packages, without a container, each with `t.Parallel()`
- [ ] 1.3 Unit tests of `cmd/duq` and `cmd/duq-node` for every test of `test/e2e` whose subject is the program's
      arguments, configuration, exit status or text (D-4)
- [ ] 1.4 `test/integration`: one Postgres and one NATS; the migrations; the contract suites against the adapters of
      Postgres and JetStream; the bus (D-2)
- [ ] 1.5 Every other test brought under D-1: no `os/exec`, no listener, no sleep, no machine environment;
      `t.Parallel()`

## 2. Code

- [ ] 2.1 `cmd/duq`, `cmd/duq-node`: the function `main` calls (D-4)
- [ ] 2.2 Removal of `test/e2e`, of the identity adapter's own test and of the contract tests that install a runtime
- [ ] 2.3 `TestMain` of `test/integration` and `test/compose`: nothing is started under `-short` (D-2)
- [ ] 2.4 `.golangci.yaml`: the rules of D-2 and D-3
- [ ] 2.5 The spec delta for a `Pipeline:` scenario whose test is removed without a successor (D-4)
- [ ] 2.6 `AGENTS.md` (the rule, the cycle, the commands, the table rows), `docs/architecture.md` (`A-14`),
      `docs/capabilities.md`

## 3. Checks

- [ ] 3.1 `go test -short -race -count=1 ./...` green on a machine without Docker; build, lint, govulncheck,
      gitleaks, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit (all tests, with Docker), merged by rebase

## 4. Production

- [ ] 4.1 `Pipeline: The tests step is shorter` on the pipeline run of the merge
