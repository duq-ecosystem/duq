## Why

A pull request reaches `master` only when its branch is up to date with it, so with several pull requests open each
merge sends every other one back to be updated and checked again. A merge queue of GitHub does that itself: it
builds each pull request on top of the ones before it and merges it once the required checks pass there. A probe on
a scratch branch (pull request 185) showed what stands in the way: on the commit of a merge group only the checks of
GitHub Actions report, and `SonarCloud Code Analysis`, which `master` requires, never does.

## What Changes

- `master` takes pull requests through a merge queue, merged by rebase, one required check: `check`.
- The code analysis of SonarQube Cloud stays what stops a pull request: the job `check` of a pull request ends by
  reading the check `SonarCloud Code Analysis` of the pull request's head commit and fails unless it succeeded. The
  analysis itself stays the application's own; the pipeline gains no token of SonarQube Cloud.
- `SonarCloud Code Analysis` leaves the list of the required checks of `master`, where a merge group can never
  satisfy it; "branches up to date before merging" is turned off, which the queue replaces.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: how a pull request reaches `master`.

## Impact

Code: `.github/workflows/ci.yaml` (one step of the job `check`, the permission `checks: read`), `AGENTS.md` (the row
of `ci.yaml`, the boundary on how a branch reaches `master`).
Settings of the repository, changed by the GitHub API and named in the tasks: the ruleset `master` gains the rule
`merge_queue`; the classic protection of `master` keeps `check` as its one required check and drops `strict`.
Stored: nothing.
Dependencies: none; no new secret.
Deliberately absent: an analysis run by the pipeline with a token of SonarQube Cloud; a check reported for a merge
group in the name of SonarQube Cloud; batching of merges (one pull request per merge group).
