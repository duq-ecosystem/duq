## 1. Parallel suite execution and standalone `duq eval` (`internal/evals`, `cmd/duq`)

- [x] 1.1 Add `Config.Parallel` concurrent case execution to `internal/evals` (`evals.go`, `cases.go`, `evals_test.go`) preserving deterministic case ordering and thread safety under `-race`
- [x] 1.2 Add standalone Postgres-free `duq eval [--json]` execution in `cmd/duq/eval.go` (reading non-runtime provider credentials from standard input via `p.line()` and setting `Parallel: !named.adapter.Runtime`) with unit tests in `cmd/duq/eval_test.go`

## 2. Separate on-demand `evals` workflow job and documentation (`.github/workflows/ci.yaml`, `docs/`, `AGENTS.md`)

- [x] 2.1 Remove `Evaluate` from `release`, add `target=evals` and the dedicated `evals` job (`$GITHUB_STEP_SUMMARY` + 14-day `evals-report` artifact against live `native` engine via `secrets.EVAL_API_KEY`) in `.github/workflows/ci.yaml`, and update `docs/architecture.md` (`A-14`) and `AGENTS.md`

## Production verification

- [ ] Verify PR CI finishes under three minutes with all checks, `mutation-diff`, and SonarQube Cloud green, merges to `master`, deploys cleanly, passes live `gh workflow run ci.yaml -f target=evals` on GitHub Actions against the real model provider within three minutes, and archives `evals`
