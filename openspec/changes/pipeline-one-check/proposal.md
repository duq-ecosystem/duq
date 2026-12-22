## Why

A commit that reaches `master` is checked twice. The merge queue checks it as a merge group, with a limit of thirty
minutes; then it pushes the same commit to `master`, and the pipeline of the push runs every check again, with a
limit of two minutes, before it publishes the image and deploys.

The second run decides nothing the first has not decided, and it is the one that fails:

- The runs 50984353153 and 50982371190 of `master` were stopped by the limit with every test green. No image of
  their commits was published and nothing was deployed. Both commits had passed their merge groups.
- When a push A is green and the push B after it is stopped by the limit, the job `release` of A prints
  `superseded by a newer push` and ends green: production stays on the commit before A with a green run.

What was layered over it, each to keep the second run under two minutes or out of its way: the deployment moved out
of the job `check` "outside the limit" (`pipeline-trust`), so that "within two minutes" no longer bounds the way to
production; `GORACE: atexit_sleep_ms=0`, which drops the race detector's last second, with a pass-through in the
step shell and in a test and a linter exclusion for it; the mode `pull` of the environment action, which fails a push
whose environment image no branch built, a state the queue itself makes when two pull requests change the inputs.
And the warm-up of the environment image compiles the tests without the coverage the step `Tests` asks for since
the analysis reads it, so every run compiles them again.

The origin is one: the deployment hangs on a second check of a commit already checked.

## What Changes

- A commit is checked once. The job `check` runs for a pull request and for a merge group, not for a push.
  **BREAKING** for whoever pushed to `master` past the queue: such a push is not checked and has no image.
- The merge group of this repository publishes the image of its commit after its checks pass.
- A push to `master` runs the job `release` alone, with the job `analysis` beside it: it deploys the image its merge
  group published, then releases. Its limit of two minutes now bounds the whole way from the push to production.
- The analysis of `master` reads the coverage its merge group's run uploaded.
- A pull request of a fork is not analysed; before, its job `analysis` ran without a token and failed.
- The warm-up of the environment image compiles the tests as the step `Tests` does, coverage included.
- `GORACE: atexit_sleep_ms=0`, its two pass-throughs and the linter exclusion go. The mode `pull` of the environment
  action and its message go.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: which event checks a commit, which publishes its image, what a push to `master` runs, what the
  analysis of `master` reads, and the fork.

## Requirements of open changes this change builds on

`pipeline-trust`, unarchived on `master`, last modified `A push to master reaches production within two minutes`
(removed here) and `A green master is deployed and verified`, and added `The limit of the checks stops no deployment` and
`The pipeline checks a merge group`; they are taken from `openspec/changes/pipeline-trust/specs/foundation/spec.md`.
The other requirements are taken from `openspec/specs/foundation/spec.md`. `pipeline-trust` is archived first.

## Impact

Files: `.github/workflows/ci.yaml`, `.github/actions/environment/action.yaml`, `.github/ci/in-environment`,
`.github/workflows/environment.yaml` (its comment), `build/ci/Dockerfile` (the warm-up command),
`test/integration/programs_test.go` (the pass-through of `GORACE`), `.golangci.yaml` (the exclusion of
`os.LookupEnv` for the tests), `AGENTS.md` (the row of `ci.yaml`, and three rows that stood twice).

Stored: nothing. Settings of the repository: none changes; the required checks of `master` stay `check` and
`analysis`, which a merge group reports as before.

Dependencies: none added, none removed.

Deliberately absent:

- No second check on the push "to be sure": the commit of a push is the commit of its merge group, bit for bit.
- No change of the limit of two minutes.
- No change of how the environment image is tagged. With no check under the limit, a cache of another branch's code
  in the image costs seconds of a thirty-minute run and decides nothing.
- No retry of a step and no `continue-on-error`.
