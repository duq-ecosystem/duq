## Why

A pull request reaches `master` only when its branch is up to date with it, so with several pull requests open each
merge sends every other one back to be updated and checked again. A merge queue of GitHub does that itself: it
builds each pull request on top of the ones before it and merges it once the required checks pass there. A probe on
a scratch branch (pull request 185) showed what stands in the way: on the commit of a merge group only the checks of
GitHub Actions report, and `SonarCloud Code Analysis`, which `master` requires and the application of SonarQube
Cloud reports by its automatic analysis, never does.

## What Changes

- The code analysis of SonarQube Cloud is run by the pipeline, in a job `analysis` of its own: of every pull
  request, which the job fails when the quality gate fails, and of every push to `master`. The automatic analysis of
  the application is turned off.
- `master` requires the checks `check` and `analysis`; `SonarCloud Code Analysis` leaves the list.
- `master` takes pull requests through a merge queue, merged by rebase; "branches up to date before merging" is
  turned off, which the queue replaces.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: how a pull request reaches `master`, and who runs the code analysis.

## Impact

Code: `.github/workflows/ci.yaml` (the job `analysis`), `AGENTS.md` (the row of `ci.yaml`, the boundary on how a
branch reaches `master`).
Settings outside the repository, named in the tasks: the secret `SONAR_TOKEN` of the repository, placed by the
project owner; the automatic analysis of the project in SonarQube Cloud, turned off; the required checks of `master`
and the rule `merge_queue` of its ruleset, by the GitHub API.
Stored: nothing.
Dependencies: the action `SonarSource/sonarqube-scan-action` v9.0.0, pinned by its commit.
Deliberately absent: an analysis of a merge group; a check reported for a merge group in the name of SonarQube
Cloud; an analysis of a pull request from a fork, which has no secret (its job `analysis` does not run, see D-4);
batching of merges (one pull request per merge group).
