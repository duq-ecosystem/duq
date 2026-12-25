## 1. Pipeline triggers and diff-scoped mutation gate (`mutation-diff`)

- [x] 1.1 Update `.github/workflows/ci.yaml` triggers (`schedule` nightly cron and `workflow_dispatch` `target` choice defaulting to `release`) and guard existing jobs (`check`, `web`, `voice`, `tests`, `analysis`, `release`) so scheduled and `target=mutation` runs execute only `mutation` and `mutation-report`
- [x] 1.2 Add `mutation-diff` job to `.github/workflows/ci.yaml` running side-by-side on `pull_request` and unchecked `merge_group` across changed Go packages (`gremlins` `v0.10.2`), changed Mini App line ranges (`@stryker-mutator/core` `10.2.0`), and changed speech service functions (`mutmut` `3.10.0`), publishing summaries to `$GITHUB_STEP_SUMMARY` and enforcing the assertion efficacy gate within two minutes

## 2. Sharded nightly/manual full sweep (`mutation` and `mutation-report`) and documentation

- [x] 2.1 Add 18-shard `mutation` matrix (`go-1`..`go-11`, `web-1`..`web-4`, `voice-1`..`voice-3`), live `mutation-report` aggregator job, `step.Timed` canceled-context race fix, and Antigravity steering out-of-order refusal fix, writing unified Markdown reports to `$GITHUB_STEP_SUMMARY` and uploading the 14-day `mutation-report` artifact within two minutes
- [x] 2.2 Update `.github/workflows/ci.yaml` description in `AGENTS.md` and verify `openspec validate --all --strict`, `go test -short -race -count=1 ./...`, `golangci-lint run`, and YAML/shell syntax checks locally

## Production verification

- [ ] Verify the pull request pipeline run finishes under two minutes with `mutation-diff` and SonarQube Cloud green, merges to `master`, deploys to production within two minutes, `/health` reports the deployed commit, and an on-demand `workflow_dispatch` (`target=mutation`) run on `master` finishes all 18 shards and `mutation-report` under two minutes with `$GITHUB_STEP_SUMMARY` and the `mutation-report` artifact saved
