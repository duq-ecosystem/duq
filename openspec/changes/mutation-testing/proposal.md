# Proposal

## Why

Line and diff coverage (`diff-cover` and SonarQube Cloud) verify that tests execute changed lines, but cannot detect weak or assertion-free tests that call code without checking its outputs or branches. Running full-repository mutation testing on every pull request would exceed the two-minute CI limit, whereas running diff-only mutation testing on pull requests alone misses cross-cutting regressions where a change in one file weakens how another file's behaviour is verified. We need both fast diff-scoped mutation testing on pull requests and merge groups, and a sharded nightly (plus on-demand) full-repository mutation sweep that finishes within two minutes and saves actionable reports.

## What Changes

- Add parallel diff-scoped mutation testing (`mutation-diff`) to `.github/workflows/ci.yaml` on `pull_request` and unchecked `merge_group` runs across changed production Go packages (`gremlins` `v0.10.2` with `--schemata --diff`), changed Mini App source line ranges (`@stryker-mutator/core` `10.2.0` + `@stryker-mutator/vitest-runner` `10.2.0`), and changed speech service functions (`mutmut` `3.10.0`), writing per-diff results to `$GITHUB_STEP_SUMMARY` and failing on weak or assertion-free tests.
- Add `schedule` (`cron: '0 3 * * *'`) and `workflow_dispatch` `target` choice (`release` default, `mutation` on-demand) to `.github/workflows/ci.yaml`, keeping existing pull request, merge group, push, and default `workflow_dispatch` release behaviour unchanged while guarding existing jobs from running on `schedule` or `target=mutation`.
- Add sharded full-repository mutation testing (`mutation`, 18 balanced Wave-1 shards: `go-1`..`go-11`, `web-1`..`web-4`, `voice-1`..`voice-3`) and a live aggregator job (`mutation-report`) that finishes within the two-minute deadline, writes a unified efficacy and surviving-mutants Markdown table to `$GITHUB_STEP_SUMMARY`, and uploads the `mutation-report` artifact (`mutation-summary.md` and normalized JSON reports) with `retention-days: 14`.
- Fix `step.Timed` (`internal/engine/step/step.go`) so an answer arriving after the bounded context has already ended still stops the runtime and returns the ended context's error, and fix Antigravity steering (`internal/engine/antigravity/runtime.go`) so a refused later prompt whose error arrives after the completed answer of the prompt before it leaves the step to the completed prompt without sending another.
- Nothing is stored in Postgres; deliberately absent are any second workflow file, any helper script outside `.github/workflows/ci.yaml`, and any edits to `voice/pyproject.toml` or `voice/uv.lock` (preserving the Docker `voice-venv` cache hash).

## Capabilities

### New Capabilities

### Modified Capabilities

- `architecture`: `step.Timed` stops the runtime and returns the context error even when the step function returned nil after context cancellation.
- `engine-isolation`: Antigravity steering preserves the completed open prompt's answer and sends no further prompts when a later prompt's refusal arrives after the open prompt's answer.
- `test-pyramid`: diff-scoped mutation gate on pull requests and merge groups plus sharded nightly and on-demand full-repository mutation sweeps with `$GITHUB_STEP_SUMMARY` and 14-day artifact reports, all inside `.github/workflows/ci.yaml` within the two-minute limit.

## Impact

`.github/workflows/ci.yaml` and `AGENTS.md` (documenting the `mutation-diff`, `mutation`, and `mutation-report` pipeline jobs). Every CI run remains strictly under the two-minute deadline.
