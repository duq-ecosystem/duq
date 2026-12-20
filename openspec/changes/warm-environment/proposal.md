## Why

A push to `master` must reach production within two minutes, and the job is stopped at that moment. The pipeline
keeps within it because the CI environment image holds the compiled packages and the linter's results. That image is
built only when one of its inputs changes — the Dockerfiles and the module files — so what it holds is the code as it
was at the last such change. Every package changed since is compiled and linted again in every run. After one day of
work the linter went from 5 to 16 seconds and the tests from 37 to 50, and a push ran for 2:04: production was
deployed, the job was cancelled, and the release was skipped.

## What Changes

- Every push to a branch builds the CI environment image from the files of that branch and pushes it under the tag
  of its inputs, in place of the earlier image of that tag. The layer cache of the registry makes a push that changes
  no file the image copies a build of cached layers.
- The pipeline is otherwise unchanged: `master` builds nothing and uses the image by the digest the tag resolves to.

## What is stored

Nothing new. The image `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>` and the cache
`ghcr.io/duq-ecosystem/duq-ci-cache` exist already; the tag now moves to the latest build.

## What is deliberately absent

- A build on `master`, and a second image or tag per commit.
- A required check for the workflow `environment`: a pull request of a fork cannot push an image.
- A change of the two-minute limit.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: a branch builds the CI environment image at every push, from its own files.

## Impact

- `.github/workflows/environment.yaml`; `AGENTS.md` (the row of that workflow).
