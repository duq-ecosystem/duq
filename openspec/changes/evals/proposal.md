## Why

Running `go test ./internal/evals` inside the `release` job only re-ran mock-backed unit assertions instead of measuring real LLM drift, while running live multi-turn LLM evaluations on every general PR or push would violate `A-14` and slow routine commits. Behavioral `evals` must instead be an independent on-demand job in `.github/workflows/ci.yaml` (`workflow_dispatch` with `target=evals`), triggered explicitly when persona, context, compaction, or voice behavior changes, and must execute its multi-turn cases concurrently so live LLM evaluation finishes well inside the three-minute cutoff.

## What Changes

- Add `Config.Parallel` to `internal/evals`: when enabled, `evals.Run` executes all 7 multi-turn behavioral cases concurrently in independent in-memory sessions while preserving canonical deterministic ordering in `Report.Cases`.
- Extend `duq eval [--json]` in `cmd/duq/eval.go` with standalone Postgres-free execution when `DUQ_ENGINE` is set without `DUQ_POSTGRES_DSN` (reading a non-runtime engine's API key from standard input via `p.line()`, matching `duq credential`), and enable `Config.Parallel` automatically for stateless non-runtime engines (`!named.adapter.Runtime`).
- Remove the `Evaluate` step from `release` in `.github/workflows/ci.yaml`, add `evals` to `workflow_dispatch.inputs.target` (`release`, `mutation`, `evals`), restrict `release` to `target=release` (or empty), and add the dedicated `evals` job (`if: github.event_name == 'workflow_dispatch' && github.event.inputs.target == 'evals'`) that runs `duq eval --json` against the live `native` model provider using `secrets.EVAL_API_KEY`, publishes a Markdown scorecard to `$GITHUB_STEP_SUMMARY`, uploads the 14-day `evals-report` artifact (`evals-summary.md` and `evals-verdict.json`), and fails when drift exceeds `internal/evals/baseline.json`.
- Update `A-14` in `docs/architecture.md` and the `.github/workflows/ci.yaml` row in `AGENTS.md` to document the separate manual `target=evals` job alongside `target=mutation`.
- Stored state: `internal/evals/baseline.json` in git and `EVAL_API_KEY` in GitHub Actions repository secrets; zero database tables, zero migrations, and zero new `.env.example` variables. Deliberately absent: live model calls during general `pull_request`, `merge_group`, `push`, or `release` runs.

## Capabilities

### Modified Capabilities
- `evals`: Parallel multi-turn suite execution (`Config.Parallel`), standalone Postgres-free `duq eval` reading provider credentials from standard input, and a dedicated on-demand `evals` job in `.github/workflows/ci.yaml` (`workflow_dispatch` `target=evals`).

## Impact

- `internal/evals/evals.go`, `internal/evals/cases.go`, `internal/evals/evals_test.go`
- `cmd/duq/eval.go`, `cmd/duq/eval_test.go`
- `.github/workflows/ci.yaml`, `docs/architecture.md`, `AGENTS.md`
