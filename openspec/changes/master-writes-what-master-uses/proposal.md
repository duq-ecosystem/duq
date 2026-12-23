## Why

The product that reaches production is built in the CI environment image `ghcr.io/duq-ecosystem/duq-ci:<hash of the
inputs>`: the job `check` of a merge group builds the image of its commit with `BUILDER="$CI_IMAGE"`
(`.github/workflows/ci.yaml`). That tag is written by the workflow `environment` at every push to any branch but
`master`, "in place of the earlier image of its tag" (`.github/workflows/environment.yaml`,
`.github/actions/environment/action.yaml`). The hash names seven files, and the image is built from more: every file
the stage `warm` copies, and the action's own text. So the image `master` builds its product from is whatever the
last branch pushed, and a branch that changes how the image is built, without changing one of the seven files,
changes it for `master` before any check of that change ran.

The job `check` of a pull request holds `packages: write` (`ci.yaml`). It runs the code of the branch, its tests,
with the Docker daemon of a runner that is logged in to the registry with that token. Only the step `Publish` of a
merge group needs it. A job that runs the code of a branch holds a token that can replace the product image.

The origin of both is one: nothing in the pipeline tells what a branch writes from what `master` reads. One tag and
one cache serve both, and one job both runs a branch's code and publishes.

The lead named this no defect in `pipeline-trust` (D-1): a workflow of a branch can ask for any permission, so
nothing in a file stops a person who may write the repository. That stays true, and this change adds no secret, no
setting of the repository or of a package and no digest kept in a file. It makes the pipeline as it is written keep
the two apart, by GitHub's documented practice: the `GITHUB_TOKEN` reads by default, and a job that needs more is
given more, that job alone (<https://docs.github.com/en/actions/reference/security/secure-use>).

## What Changes

- **A branch pushes the environment image under the tag of the branches**, `duq-ci:branch-<hash of the inputs>`,
  and writes the cache `duq-ci-cache:branch`. A pull request runs in that image.
- **A push to `master` builds the environment image of `master`**, `duq-ci:<hash of the inputs>`, and writes the
  cache `duq-ci-cache`. A merge group runs in that image and builds the product from it. No run of a branch names
  that tag or that cache to write it.
- **The job `check` holds `packages: read`**, for a pull request and for a merge group alike. It publishes
  nothing: a merge group whose checks passed keeps the image of its commit, the one its tests ran on, as the
  artifact `image` of its run.
- **The job `release` of the push publishes that image** before it deploys it: it downloads the artifact of the
  run of the merge group of its commit, loads it and pushes it under the commit. It is the one job that writes the
  product image, in the environment `production`, which admits `master` only.
- `AGENTS.md`: the rows of `ci.yaml`, `environment.yaml` and `.github/actions/environment`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: who writes the environment image and the product image, and which image a run uses. The delta is
  written over the requirements as `pipeline-trust`, `pipeline-one-check` and `image-form-one-rule` leave them, and
  is archived after them.

## Impact

- Files: `.github/workflows/ci.yaml`, `.github/workflows/environment.yaml`,
  `.github/actions/environment/action.yaml`, `AGENTS.md`, and the comment at the head of `build/ci/Dockerfile`,
  which said that a branch builds the image. No Go code.
- Stored: in the registry, the tag `branch-<hash>` of the package `duq-ci` and the tag `branch` of the package
  `duq-ci-cache`, each written in place of its earlier image. In the run of a merge group, the artifact `image`,
  kept for the repository's retention of artifacts. Nothing in Postgres.
- Settings of the repository and of the packages: none changes. The required checks stay `check` and `analysis`.
- Dependencies: none added.

## Deliberately absent

- No secret, no token of a person, no role of a package, no attestation and no digest kept in a file: the owner
  ruled out what he sets by hand, and the lead ruled out the digest.
- No protection against a person who may write the repository: a workflow of a branch can still ask for
  `packages: write` and push any tag. Only a setting of the package would refuse it.
- No copy of an upstream image by `master`: a copy is named by the digest of the original wherever it is used, so
  a branch that writes it can make it stand for nothing else.
- No image of a commit of `master` whose run was passed over: the job `release` runs one at a time, and GitHub
  cancels a run that waits when a later push arrives. Such a commit is never deployed, and its artifact is kept.
- No per-branch tag: the branches share one image, as they share one today, so a new branch finds an image at its
  first run.
