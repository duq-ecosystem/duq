## Why

The pipeline of `duq` enforced its two-minute rule only by GitHub's per-job `timeout-minutes: 2` (which counts from runner acquisition rather than `run_started_at`, allowing runs with queue wait to exceed 120 seconds) and by a sequential post-factum check at the end of `analysis` (allowing slow steps such as SonarQube or `Publish` to run past two minutes before failing, and uploading the `checked` artifact before the time check ran). In addition, `analysis` did not verify the outcome of `web`, `voice` or `mirror` and waited out the full two minutes whenever a test job failed, `Deploy` passed zero or negative durations to GNU `timeout` once `Publish` crossed 120 seconds, and unpruned caches plus Docker layer ordering pushed normal runs right up against the two-minute ceiling.

## What Changes

- **Immediate hard cutoff from `run_started_at` in every job.** Every job starts a background watchdog from `run_started_at` (`DEADLINE = STARTED + 116`) that kills the active step process tree on the spot when the deadline arrives, and runs an `if: always()` deadline check so the job and run fail immediately within 120 seconds without waiting for a slow step to finish. `Deploy` checks remaining seconds above zero before invoking `timeout`.
- **Fail-fast across parallel checks and gated `checked` artifact.** Matrix `tests` drops `fail-fast: false`; `analysis` polls the run's jobs while waiting for coverage and before completing, failing immediately as soon as any sibling job (`check`, `web`, `voice`, `mirror`, `tests`) fails, and uploads the `checked` artifact only as its very last step after every sibling job succeeded within the deadline. The `checked` job on `merge_group` accepts an artifact only from a workflow run whose `conclusion` is `success`.
- **Fast builds and pruned caches within the limit.** `Dockerfile` places immutable Python/venv layers before per-commit Go binaries and uses registry inline cache on `Publish`; `sonar-project.properties` excludes non-code markdown/spec directories and skips redundant JRE provisioning; `compile` prunes stale build/linter cache entries and module download zips so cache restores stay fast.

## Capabilities

### Modified Capabilities

- `foundation`: immediate two-minute cutoff from run start across all jobs, fail-fast sibling verification before recording `checked`, and Docker/cache hygiene keeping runs well under 120 seconds.

## Impact

`.github/workflows/ci.yaml`, `Dockerfile`, `sonar-project.properties`. Nothing is stored in the product database; no variable, port, or installation command changes.
