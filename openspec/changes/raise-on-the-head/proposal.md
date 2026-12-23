## Why

Two merges some seconds apart broke the pipeline of `master`. The job `raise` of the older push ran after the release
of `0.3.8.0` was merged, did not have it in its commit and opened the pull request of `0.3.8.0` again, which held up
every later release. The analysis of the older push ended after that of the newer one, and SonarQube Cloud, which
refuses a report older than its last, failed the run.

## What Changes

- The job `raise` works on the head `master` has once no release pull request is open.
- The analysis of a push is ended by that of the next push. The head of `master` is analysed whole every time.

## Capabilities

### New Capabilities

### Modified Capabilities

- `foundation`: the job `raise` and the job `analysis`

## Impact

`.github/workflows/ci.yaml`. No check is removed, and no step is added.
