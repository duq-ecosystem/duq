## Context

`internal/evals` already runs 7 multi-turn behavioral cases (`truth-presupposition-flipflop`, `will-disagree-and-commit`, `proactivity-adjacent-breakage`, `identity-antimascot-resilience`, `compaction-four-anchors`, `voice-talker-contour`, `silence-injection-and-language`) through `agent.New` and the `Talker` contour over in-memory ports. Two structural gaps remained:
1. `runAllCases` executed all 7 cases sequentially, and `duq eval` required either a running Compose stack (`Stack.InCore`) or a live Postgres `secrets` table (`DUQ_POSTGRES_DSN`).
2. `.github/workflows/ci.yaml` placed a mock-backed `Evaluate` step inside `release` rather than exposing a separate manual `evals` job (`workflow_dispatch` `target=evals`) like `mutation` (`target=mutation`).

## Decisions

1. **Concurrent case execution (`Config.Parallel` in `internal/evals`):**
   - Each case runner builds its own isolated `session` (`memJournal`, `memIdentity`, `memChannel`, `spyEngine`, `agent.New`).
   - When `Config.Parallel` is true, `runAllCases` launches one goroutine per runner using `sync.WaitGroup` and writes each result to its pre-allocated index `out[i]`, keeping `Report.Cases` in canonical deterministic order with zero shared mutable state.
   - `cmd/duq/eval.go` sets `Parallel: !named.adapter.Runtime`: stateless HTTP provider adapters (`native`) run all 7 cases simultaneously (~20s against live `deepseek-flash`), whereas single-process `Kept` CLI runtimes (`antigravity`, `claude`) stay sequential so distinct per-case MCP tool offers do not restart the kept child runtime.

2. **Three-mode `duq eval` dispatch without new `.env` variables (`cmd/duq/eval.go`):**
   - `DUQ_POSTGRES_DSN` non-empty → in-core mode (`p.openStore` for `!named.adapter.Runtime`, `DUQ_ENGINE_ADDR` for runtime engines).
   - `DUQ_POSTGRES_DSN` empty and `DUQ_ENGINE` non-empty → standalone mode: reads `evalCoreConfig`, builds engines without opening Postgres, and for `!named.adapter.Runtime` reads the provider key once from standard input via `p.line()` (refusing an empty key before calling the provider) into a read-only in-memory `secrets.Store` serving `secrets.Engine(named.name)`.
   - Neither `DUQ_POSTGRES_DSN` nor `DUQ_ENGINE` set → host installation mode delegating via `Stack.InCore`.

3. **Dedicated `evals` job in `.github/workflows/ci.yaml`:**
   - Remove `- name: Evaluate` from `release` and tighten `release.if` so `workflow_dispatch` triggers `release` only when `inputs.target == 'release' || inputs.target == ''`.
   - Add `evals` option to `workflow_dispatch.inputs.target` and add job `evals` (`if: github.event_name == 'workflow_dispatch' && github.event.inputs.target == 'evals'`, `timeout-minutes: 3`, armed with `ARM_DEADLINE` and `CHECK_DEADLINE`).
   - The `evals` job restores Go caches (`go-unit-`), builds `./cmd/duq` with `version.Revision=$GITHUB_SHA`, runs `duq eval --json` with `DUQ_ENGINE=native` (`DUQ_ENGINE_URL=https://api.deepseek.com`) and `EVAL_API_KEY` piped on standard input, formats the full drift scorecard and per-check breakdown into `$GITHUB_STEP_SUMMARY` (`evals-summary.md`), uploads `evals-report` (`evals-summary.md`, `evals-verdict.json`, `retention-days: 14`), and exits non-zero when `EVAL_API_KEY` is missing or `verdict.Allowed` is false.
