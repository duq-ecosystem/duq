# Design

## Overview

Mutation testing runs in two complementary modes inside the single `.github/workflows/ci.yaml` file, using standard off-the-shelf mutation engines for all three ecosystems (`gremlins` `v0.10.2` for Go, `@stryker-mutator/core` `10.2.0` + `@stryker-mutator/vitest-runner` `10.2.0` for TypeScript/Preact in `web/`, and `mutmut` `3.10.0` for Python in `voice/`), with every job armed by `ARM_DEADLINE` and verified by `CHECK_DEADLINE` within two minutes.

## Mechanisms

### D-1: Event Triggers and Isolation of Existing Jobs

- `on:` in `.github/workflows/ci.yaml` adds `schedule:` (`- cron: '0 3 * * *'`) and an optional `workflow_dispatch` choice input `target` (`release` default, `mutation` option).
- Existing check jobs (`check`, `web`, `voice`, `tests`) add `&& github.event_name != 'schedule'` (and do not run on `workflow_dispatch`).
- `analysis` runs only on `pull_request`, `merge_group`, and `push` (`github.event_name != 'workflow_dispatch' && github.event_name != 'schedule'`). On `pull_request` and `merge_group`, `analysis` already polls all sibling jobs in the run and aborts immediately if any sibling job (including `mutation-diff`) fails before recording `checked-$BASE-$tree`.
- `release` runs on `push` to `master` and on `workflow_dispatch` when `github.event.inputs.target != 'mutation'`, preserving default manual release behaviour identically.

### D-2: Mode A — Parallel Diff-Scoped Mutation on Pull Requests and Merge Groups (`mutation-diff`)

- `mutation-diff` runs side-by-side (`needs: checked`) on `pull_request` and unchecked `merge_group` events.
- `DIFF_BASE` is resolved identically to `analysis` (`git rev-parse 'HEAD^1'` on `pull_request`, `$BASE` on `merge_group`).
- **Go (`gremlins` `v0.10.2`)**: Downloads `gremlins_0.10.2_linux_amd64.tar.gz` verified by SHA-256 (`b026d1e147253575f2b61c9a17f19e358dab0d74c194680c67fc6803702a5f69`). Identifies changed production Go directories under `cmd/` and `internal/` (excluding `internal/gen`, `*test` double packages, `cmd/*/{main,outside}.go`, and packages without unit `*_test.go` files) and runs `gremlins unleash --schemata --diff "$DIFF_BASE" --timeout-max 3s --fail-on errored -o "$RUNNER_TEMP/mutation-go.json"` with child-package `-E` exclusions so parent directories do not walk unchanged subpackages.
- **Mini App (`web/`, Stryker `10.2.0`)**: When production `web/src/*.{ts,tsx}` files (excluding `*.test.ts*`, `src/gen/**`, `src/main.tsx`) change in `git diff -U0 "$DIFF_BASE"...HEAD`, extracts changed line ranges `src/<file>:<start>-<end>` (capped to 120 changed lines in PR diff mode so runtime stays under 40s), runs Stryker with `@stryker-mutator/vitest-runner@10.2.0` and `happy-dom@21.0.4` in `$RUNNER_TEMP/web-mut` (keeping the workspace clean) with core logic mutators (excluding `StringLiteral`, `ObjectLiteral`, `ArrayDeclaration`, `OptionalChaining`, `BlockStatement`, `MethodExpression`, `ArrowFunction`, `ConditionalExpression`).
- **Speech service (`voice/`, `mutmut` `3.10.0`)**: When production `voice/src/duq_voice/*.py` files (excluding `gen/*`, `__main__.py`, `__init__.py`) change, parses changed function/method definitions via Python `ast` + `git diff -U0`, copies `voice/` to `$RUNNER_TEMP/voice-mut` with an ephemeral `setup.cfg` (`process_isolation = forkserver`, `mutate_only_covered_lines = true`, `disable_mutation_types = string, argument, assignment`), and runs `/tmp/uv run --no-build --python 3.12 --with mutmut==3.10.0 mutmut run --max-children 4 <changed_patterns>` without modifying `voice/pyproject.toml` or `voice/uv.lock`.
- **Assertion Efficacy Gate**: For each mutated ecosystem, writes a summary and any surviving mutants to `$GITHUB_STEP_SUMMARY`. Fails if `errored > 0`, if `2 <= (killed + lived) < 4` and `killed == 0` (rejecting assertion-free phony tests while tolerating a single equivalent boundary mutant), or if `(killed + lived) >= 4` and `killed / (killed + lived)` is below `60%` (`50%` for UI JSX components in `web/`).

### D-3: Mode B — Sharded Full Sweep (`mutation`) and Saved Report (`mutation-report`)

- Triggered on `schedule` (`0 3 * * *`) and `workflow_dispatch` with `target == 'mutation'`.
- **18 Wave-1 Shards (`mutation` matrix)** + **1 Live Aggregator (`mutation-report`)** = 19 concurrent jobs (fitting in a single wave within GitHub's 20-runner organization pool so zero shards wait in queue behind `run_started_at`):
  - `go-1`..`go-11`: Dynamic Greedy-LPT operator-density bin-packing across pairwise-disjoint unit-tested production subtrees in `./cmd/... ./internal/...` (`cmd/<prog>`, `internal/{connectors,engine,channel}/<sub>`, `internal/<top>`, excluding `internal/gen`, `<port>test`, and `cmd/*/{main,outside}.go`), running `--schemata --timeout-max 1s`, and `actions/cache` persistence of `~/.cache/mutation`.
  - `web-1`..`web-4`: Dynamic Greedy-LPT 150-line chunk partitioning of `web/src/**/*.{ts,tsx}` (excluding tests, `src/gen/**`, `src/main.tsx`), running Stryker `10.2.0` (`happy-dom`, core logic mutators, `--incremental`) and caching the incremental verdict file per shard.
  - `voice-1`..`voice-3`: Dynamic Greedy-LPT file-size bin-packing of `voice/src/duq_voice/*.py` (excluding `gen/*`, `__main__.py`, `__init__.py`) via `only_mutate` in ephemeral `setup.cfg`, running `mutmut` `3.10.0` (`forkserver`, `--no-build`).
- Each shard writes normalized JSON `mutation-<part>.json` (`part`, `ecosystem`, `tool`, `killed`, `lived`, `timed_out`, `not_covered`, `errored`, `elapsed_seconds`, `survived: [{file, line, mutator, detail}]`) and uploads artifact `mutation-<part>` (`retention-days: 1`).
- **`mutation-report`**: Starts at `T = 0s` alongside `mutation`, polls sibling job completion via `gh api`, downloads each `mutation-<part>` artifact as soon as it appears, builds `mutation-summary.md` + `mutation-full.json`, writes the full overview, per-shard table, and surviving-mutant locations (`file:line`) to `$GITHUB_STEP_SUMMARY`, uploads `mutation-report` (`retention-days: 14`), verifies `CHECK_DEADLINE`, and exits non-zero if any shard failed/errored or overall repository efficacy falls below `65%`.
