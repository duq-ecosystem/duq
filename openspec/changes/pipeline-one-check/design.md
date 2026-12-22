## Context

`ci.yaml` runs for `pull_request`, `merge_group` and a push to `master`. The ruleset of `master` holds the rule
`merge_queue` (rebase, all green, one pull request a group): a pull request reaches `master` only when the queue
fast-forwards `master` to the head of its merge group. The commit of the push is therefore the commit of the group,
the same hash; the runs named in the proposal show it (each stopped push had a green run of the event `merge_group`
on its hash).

On a push the job `check` repeats the checks under `timeout-minutes: 2`, publishes the image, and the job `release`
(`needs: check`) deploys. The step `Tests` grew from 31–41 s to 46–54 s when `-coverpkg` was added for the analysis:
the stage `warm` of `build/ci/Dockerfile` compiles the tests without it, and the build cache keys a test binary by
its coverage.

## Structure

No package, port, table, variable or dependency is added. The files of the pipeline change:

| File | What changes | Decision |
|---|---|---|
| `.github/workflows/ci.yaml`, job `check` | Runs when the event is not `push`; one limit, 30 minutes; `PUBLISH` is true for a merge group of this repository; `BASE` has two forms; `GORACE` goes; the environment in the mode `load` | D-1, D-2, D-5 |
| `ci.yaml`, job `analysis` | Runs for a push, and for a pull request whose branch is of this repository; finds the run whose coverage it reads; `actions: read` | D-3, D-4 |
| `ci.yaml`, job `release` | No `needs`; otherwise as it is | D-1 |
| `.github/actions/environment/action.yaml` | The mode `pull` and its message go | D-2 |
| `.github/ci/in-environment`, `test/integration/programs_test.go`, `.golangci.yaml` | The pass-through of `GORACE` goes, and the exclusion of `os.LookupEnv` in the tests with it | D-5 |
| `build/ci/Dockerfile`, stage `warm` | `go test -race -count=1 -coverpkg=./... -exec /bin/true ./...` | D-6 |

Read for it: GitHub's documentation of the event `merge_group` and of merge queues ("the merge queue creates a
temporary branch … and fast-forwards the base branch"), of `jobs.<id>.if` with `needs` ("a job that is skipped
reports its status as success", and a job that needs a skipped job is skipped unless its condition uses a status
function), of `actions/download-artifact` v8 (`run-id` with `github-token` downloads from another run and needs
`actions: read`), and `gh run list --commit --event --workflow`.

## Decisions

- **D-1 A commit is checked by its merge group, and a push deploys.** `check` has `if: github.event_name != 'push'`.
  `release` loses `needs: check`: on a push there is nothing to wait for. The image `release` deploys is the one of
  D-2. A push that did not come through the queue has no image: `duq deploy` fails at `docker pull`, loudly
  (`Deployment takes a commit of master only`).

  *Rejected:* carrying the result of the group to the push by a status or an artifact that `check` reads on the
  push: a second mechanism for a fact the registry already holds, the image of the hash. *Rejected:* keeping the
  checks on the push with a longer limit: the second check stays, and the way to production gets longer.

- **D-2 The merge group publishes.** `PUBLISH` is `github.event_name == 'merge_group'` in this repository; the step
  `Publish` is the last of `check`, after the tests, so a group with a failed check publishes nothing and is not
  merged. An image of a group that passed and was then not merged stays in the registry under its hash; no tag
  moves to it, since only `release` moves `latest`. The environment action is called in the mode `load` by every
  run; a group whose inputs no branch built (two pull requests that change `go.mod` differently) builds its own, as
  a pull request does, where the push failed with `push the change to a branch first`. The mode `pull` goes.

- **D-3 The analysis of master reads its merge group's coverage.** `analysis` keeps `needs: check`, for a pull
  request, and its condition is `!cancelled() && needs.check.result != 'failure' && …`, so that it runs on a push,
  where `check` is skipped. Its step `The run that checked the commit` sets `CHECKED`: the run's own identifier for
  a pull request; for a push, the identifier `gh run list --workflow ci --event merge_group --commit "$GITHUB_SHA"`
  returns, and the step fails with `no run of a merge group checked this commit` when there is none.
  `download-artifact` takes `run-id: CHECKED`. The artifact is kept one day; an analysis of a push run again later
  than that fails at the download, and is repeated by the next push.

- **D-4 A fork is not analysed.** For a pull request the condition asks
  `github.event.pull_request.head.repo.full_name == github.repository`. `github.repository` alone is the base
  repository for a fork's pull request too, so the old condition was true and the scan ran without `SONAR_TOKEN`.
  A skipped required check counts as passed, so a fork's pull request can be queued; `master` is analysed after it.

- **D-5 `GORACE` goes.** `atexit_sleep_ms=0` was set to save the second each race-built process waits at exit, for
  the limit; it hides a race of a goroutine that is still running in that second (`pipeline-speed`, D-4). With the
  checks under thirty minutes it has no reason. The variable, `--env GORACE` of the step shell, the pass-through in
  `start` of `test/integration/programs_test.go` and the exclusion of `os.LookupEnv` for the tests go together.

- **D-6 The warm-up compiles what the tests run.** The stage `warm` adds `-coverpkg=./...`; `-coverprofile` names
  only where the profile is written and does not change what is compiled.

## Risks

- The first push after this change is merged finds the image published by its own merge group only if that group
  ran this workflow; it does: a merge group runs the workflow of its own commit.
- The one-second pause of the race detector returns: the tests that start the built programs take about a second
  longer for each program started. Measured on this pull request's run.
- A direct push to `master` by an administrator who bypasses the ruleset deploys nothing and fails at `Deploy`.
