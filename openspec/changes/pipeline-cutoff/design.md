## Context

GitHub Actions' `timeout-minutes: 2` bounds each job from the moment a runner picks it up (`job.started_at`), not from `run_started_at`. When a job waits 10–15 seconds for a hosted runner, GitHub's own timeout does not fire until 130–135 seconds after the event. Meanwhile, the sequential `Two minutes` step at the end of `analysis` only ran after `SonarSource/sonarqube-scan-action` and the artifact uploads had already finished, letting runs last `2m 6s`–`2m 13s` and leaving a `checked-<base>-<tree>` artifact attached to a failed run. On `master`, `Publish` rebuilt and re-compressed ~500 MB of unchanged Python/venv layers because `COPY --from=build /out/bin/` invalidated them on every commit, and `Deploy` computed `timeout $((STARTED + 120 - now))` where `0` disables GNU `timeout` and negative values fail after the limit.

## Goals / Non-Goals

**Goals:**
- Abort any job on the spot at 116 seconds from `run_started_at` (leaving 4 seconds for `Post` cleanup so the entire run ends in failure strictly within 120 seconds).
- Fail `analysis` immediately when any sibling job (`check`, `web`, `voice`, `mirror`, `tests`) fails instead of polling for missing coverage until timeout, and record `checked-<base>-<tree>` only after every sibling job succeeded within the deadline.
- Keep ordinary pull request and `master` runs comfortably below 120 seconds without removing or weakening any check.

**Non-Goals:**
- Adding scripts or helper files outside `.github/workflows/ci.yaml`.
- Weakening, sampling, or skipping any linter, test, vulnerability, secret, spec, or SonarQube check.

## Decisions

### D-1 Background process-tree watchdog per job

The first step of every job queries `run_started_at` of `$GITHUB_RUN_ID` (via `gh api` with fallback to `curl` for jobs whose token lacks `actions: read`), sets `STARTED` and `DEADLINE=$((STARTED + 116))`, fails immediately if `$(date +%s) >= DEADLINE`, and spawns a detached background process (`env -u RUNNER_TRACKING_ID setsid bash -c ... </dev/null >/dev/null 2>&1 &`) holding `Runner.Worker`'s PID (`$PPID`). At `DEADLINE`, unless `$RUNNER_TEMP/steps_done` exists, the watchdog writes `$RUNNER_TEMP/timed_out` and recursively sends `SIGSTOP` then `SIGKILL` to `Runner.Worker`'s child step processes (covering both `run:` shells and `uses:` Node/Java trees such as `sonar-scanner`) and exits so `Post` cleanup runs undisturbed. A trailing `Two minutes` step (`if: always()`) touches `$RUNNER_TEMP/steps_done`, prints elapsed seconds from `STARTED`, and exits 1 if `timed_out` exists or `$(date +%s) > DEADLINE`.

### D-2 Sibling fail-fast and strict `checked` gating

- `tests` uses `fail-fast: true` (default) so a failure in one matrix part cancels the remaining parts immediately.
- While waiting for coverage artifacts and before uploading `checked`, `analysis` inspects `repos/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID/jobs?per_page=100`: if any job other than `analysis` has completed with a conclusion other than `success` or `skipped`, `analysis` prints that job's name and exits 1 at once. Before `Two minutes`, `analysis` waits until every job other than `analysis` has completed with `success` or `skipped`.
- `Keep the name of the checked files` runs as the final step of `analysis` (`if: success() && github.event_name != 'push'`), after `Two minutes`.
- `checked` on `merge_group` verifies that the workflow run owning the `checked-<base>-<tree>` artifact has `conclusion == "success"`.

### D-3 Layer ordering, inline registry cache, and pruned Go/Sonar caches

- `Dockerfile` copies `/opt/python`, `/opt/duq-voice/.venv`, and `voice/src` before the commit-stamped Go binaries from `build`, separating `voice/src` from `.venv` so code edits do not repackage the Python environment.
- `Publish` in `release` logs in to `ghcr.io` before `docker buildx bake` and enables `cache-from` (`$PRODUCT:latest` and `HEAD~1`) with `cache-to = ["type=inline"]`, avoiding re-compression and re-upload of unchanged Python layers, and `Deploy` checks `rem=$((DEADLINE - $(date +%s))); [ "$rem" -gt 0 ]` before `timeout "$rem" ssh ...`.
- `sonar-project.properties` excludes `openspec/**,docs/**,**/*.md,**/*.jsonl`, and `Analysis` passes `-Dsonar.scanner.skipJreProvisioning=true` with the runner's `JAVA_HOME_21_X64`.
- `compile` clears `~/.cache/golangci-lint` before rebuilding it on `master`, deletes module download `.zip` archives under `~/go/pkg/mod/cache/download`, and prunes `~/.cache/go-build` files older than one day so cache archives stop growing unboundedly.

## Risks / Trade-offs

- [Detached watchdog killing `Runner.Worker` itself] → Prevented by targeting only child PIDs (`pgrep -P "$worker"`) and exiting immediately after killing the active step once; `Post` steps run cleanly.
- [GitHub API rate limit from polling jobs] → `analysis` polls `/jobs` once every 2 seconds in a single loop (instead of four concurrent 1-second `gh run download` loops) and downloads each coverage artifact once when its job reports `completed`/`success`.
