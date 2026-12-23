## MODIFIED Requirements

### Requirement: The CI environment image is named by its inputs
The tag of the CI environment image SHALL hold the hash of its inputs: `Dockerfile`, `build/ci/Dockerfile`,
`build/ci/Dockerfile.dockerignore`, `go.mod`, `go.sum`, `tools/*/go.mod` and `tools/*/go.sum`; the image of the
branches has `branch-` before it. A merge group SHALL use the image of `master`, a pull request that of the
branches, by the digest its tag resolves to. A run whose image the registry lacks SHALL build it from the caches it
reads, and push nothing.

#### Scenario: Pipeline: a pull request that changes the environment builds its own
- **WHEN** a pull request changes an input of the CI environment image, and its run starts before the image of its
  push is in the registry
- **THEN** its run builds `ghcr.io/duq-ecosystem/duq-ci:branch-<hash of the inputs>`, loads it, and runs every
  check in it

#### Scenario: Pipeline: a pull request reads the environment cache
- **WHEN** a run of a pull request builds the CI environment image
- **THEN** the log of its step `Environment` shows the caches `ghcr.io/duq-ecosystem/duq-ci-cache` and
  `ghcr.io/duq-ecosystem/duq-ci-cache:branch` imported and no cache exported

#### Scenario: Pipeline: a pull request and its merge group run in different images
- **WHEN** a pull request that changes no input of the CI environment image is checked and then added to the merge
  queue
- **THEN** the step `Environment` of the run of the pull request pulls
  `ghcr.io/duq-ecosystem/duq-ci:branch-<hash of the inputs>`, and that of the run of its merge group pulls
  `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>`

### Requirement: A branch builds the CI environment image
Every push to a branch other than `master` SHALL build the CI environment image from the files of that branch and
push it as `branch-<hash of the inputs>`, in place of an earlier image of that tag. The build SHALL reuse every
unchanged layer of the cache of `master`, `ghcr.io/duq-ecosystem/duq-ci-cache`, and of its tag `branch`, and SHALL
write the layers of every stage to the tag `branch`. It SHALL write neither the image of `master` nor its cache.

#### Scenario: Pipeline: a branch that changes a dependency builds the image
- **WHEN** a commit that changes `go.sum` is pushed to a branch other than `master`
- **THEN** the workflow `environment` pushes the image tagged `branch-` and the hash of the inputs
- **AND** a later run of the pull request of that branch finds the image and builds none

#### Scenario: Pipeline: a dependency change rebuilds only the last stage
- **WHEN** a commit that changes only `go.mod` and `go.sum` is pushed to a branch other than `master`, after an
  earlier build wrote a cache
- **THEN** the log of the step `Build and push` shows the cache imported, every step of the stages `dist`, `go`,
  `tools`, `openspec` and `base` as `CACHED`, and the cache `ghcr.io/duq-ecosystem/duq-ci-cache:branch` exported to
  the registry

#### Scenario: Pipeline: a branch that changes a copied file builds the image anew
- **WHEN** a commit that changes a file the stage `warm` copies and no input of the image is pushed to a branch other
  than `master`
- **THEN** the log of the step `Build and push` shows the steps of the stage `warm` run, not `CACHED`, and the image
  pushed under the tag of the branches

#### Scenario: Pipeline: a branch that changes no copied file builds nothing anew
- **WHEN** a commit that changes only files under `openspec/` is pushed to a branch other than `master`, after an
  earlier build of the same code wrote the cache of the branches
- **THEN** the log of the step `Build and push` shows every step of the stage `warm` as `CACHED`

### Requirement: The pipeline checks a merge group
The pipeline SHALL run for the event `merge_group` every check of the job `check`, on the commit of the group, the
message contract checked against the group's base, `merge_group.base_sha`. After every check passes, the run of a
merge group SHALL keep the image of its commit, the one its tests ran on, as the artifact `image` of the run; it
SHALL publish nothing and deploy nothing. The workflow `environment` SHALL NOT run for a branch
`gh-readonly-queue/**`.

#### Scenario: Pipeline: A merge group is checked, and neither published nor deployed
- **GIVEN** a merge queue on `master` that requires the check `check`
- **WHEN** a pull request is added to the queue
- **THEN** a run of the event `merge_group` runs the job `check` on the commit `H` of the branch
  `gh-readonly-queue/master/…`, the run holds the artifact `image`, the job `release` is skipped, and the check is
  reported on that commit
- **AND** no run of the workflow `environment` exists for that branch, and the push of `H` to `master` that the
  queue then makes starts the run that publishes and deploys `H`

### Requirement: A push to master deploys within two minutes
The pipeline of a push to `master` SHALL be the job `release`, of plain sequential steps, and the job `analysis`
beside it. The job `release` SHALL be stopped and fail the moment it has run for two minutes, counted from the moment
a runner took it. It SHALL build no image: it publishes and deploys the image the merge group of its commit built.

#### Scenario: Pipeline: a push to master is deployed within the limit
- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `release`, the publication and the deployment included, completes within two minutes of the
  moment a runner took it

### Requirement: A green master is deployed and verified
For a push of commit `H` to `master`, and only while `H` is the head of `master`, the pipeline SHALL deploy it by
running `duq deploy H` on the production server, and SHALL verify there that `GET /health` and
`GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The deployment SHALL be the step of the job
`release` that follows the publication of the image of `H`. The run SHALL fail when a step or a verification fails.
Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** the merge queue pushes a commit with hash `H` to `master`, and it is still the head of `master`
- **THEN** the steps `Publish` and `Deploy` of the job `release` are green, in that order
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

### Requirement: Deployment takes a commit of master only
`duq deploy <hash>` SHALL write `duq: not a commit hash` to standard error and exit with code 2, changing nothing,
unless its only argument is 40 lowercase hexadecimal characters. It SHALL exit with a non-zero code, changing nothing
in the install directory, when the image of that commit cannot be pulled: an image is published under a commit hash
only for a commit of `master`.

#### Scenario: Deployment refuses an argument that is not a hash
- **WHEN** `duq deploy 'id; reboot'` is run, and so are `duq deploy` without an argument, with two hashes, with 39
  hexadecimal characters, with 40 uppercase hexadecimal characters, and with `-h`
- **THEN** each exits with 2 and standard error is `duq: not a commit hash`
- **AND** the program's directory is unchanged

#### Scenario: Deployment refuses a commit that is not on master
- **GIVEN** an install directory with `duq` and a `.env` whose `DUQ_IMAGE` is that of `.env.example`
- **WHEN** its `duq deploy` is run with 40 zeros, a hash that is not a commit of `master` and has no published image
- **THEN** it exits with 1, and the last line of standard error is
  `duq: docker pull --quiet ghcr.io/duq-ecosystem/duq:0000000000000000000000000000000000000000: exit status 1`
- **AND** `.env` and `duq` of the install directory are unchanged

### Requirement: The pipeline names the product image by a repository it holds

The pipeline SHALL name every image of the product by the variable `PRODUCT` of the workflow `ci`,
`ghcr.io/duq-ecosystem/duq`, and a tag it holds: the commit, the version, `latest`. No step of the pipeline SHALL
read the form of an image.

#### Scenario: Pipeline: The image of a commit is built, published and released under one repository
- **WHEN** the merge queue pushes a commit `H` whose version has no tag yet to `master`
- **THEN** the job `check` of its merge group built `ghcr.io/duq-ecosystem/duq:H`, the steps `Publish` and `Deploy`
  of the push are green, and the job `release` gave that image the tags of the version and `latest`

## REMOVED Requirements

### Requirement: The image of a commit is published by its merge group
**Reason**: The job `check` runs the code of a branch and holds no token that writes a package; the image its
merge group built is published by the job `release` of the push of its commit.
**Migration**: `The image of a commit is published by the push of the commit`, below.

## ADDED Requirements

### Requirement: The image of a commit is published by the push of the commit
The job `release` of a push of the commit `H` to `master` SHALL push to `ghcr.io/duq-ecosystem/duq`, under one tag,
the full commit hash, the image the run of the merge group of `H` built before its tests and kept as its artifact
`image`. It SHALL fail with `no run of a merge group checked this commit` when there is no such run. Nothing SHALL
be pushed from a pull request or from a merge group. Only a release SHALL move the tag `latest`.

#### Scenario: Pipeline: the push of a commit publishes the image its merge group built
- **WHEN** the merge queue pushes the commit `H` to `master`
- **THEN** the step `Publish` of the job `release` downloads the artifact `image` of the run of the event
  `merge_group` of `H` and pushes it, and `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials
- **AND** that image is of `linux/amd64` and holds `/usr/local/bin/duq` and `/usr/local/bin/duq-node`, whose
  revision is `H`

### Requirement: Master builds the CI environment image of its merge groups
Every push to `master` SHALL build the CI environment image from the files of `master` and push it under the tag of
its inputs, in place of an earlier image of that tag, reusing the layers of the cache
`ghcr.io/duq-ecosystem/duq-ci-cache` and then writing the layers of every stage to it. It SHALL be a workflow of its
own, which the job `release` does not wait for, and SHALL copy no upstream image.

#### Scenario: Pipeline: a push to master builds the image of master
- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the workflow `environment` of that push pushes `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>` and
  exports the cache `ghcr.io/duq-ecosystem/duq-ci-cache`, its step `Copy the upstream images` is skipped, and the
  job `release` of that push ends without waiting for it

#### Scenario: Pipeline: a merge group that changes the environment builds its own
- **WHEN** a pull request that changes an input of the CI environment image is added to the merge queue
- **THEN** the step `Environment` of the run of its merge group builds
  `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>` with the cache `ghcr.io/duq-ecosystem/duq-ci-cache` imported
  and no cache exported, loads it, and runs every check in it
- **AND** the push of that commit to `master` then pushes the image of that tag

### Requirement: A job that runs the code of a branch writes no package
The job `check` SHALL hold a token that reads the repository and the packages and writes nothing, for a pull request
and for a merge group. Only these SHALL write a package: the job `release` of a push to `master`, the product image;
the workflow `environment` of a push to `master`, the CI environment image of `master` and its cache; that of a push
to a branch, the image and the cache of the branches and the copies of upstream images.

#### Scenario: Pipeline: The checks of a pull request and of a merge group hold a token that reads
- **WHEN** the job `check` runs for a pull request, and for its merge group
- **THEN** the log of its step `Set up job` shows the permissions of its token as `Contents: read`, `Metadata: read`
  and `Packages: read`
