## MODIFIED Requirements

### Requirement: Every change is checked by one pipeline
On every pull request and every merge group the pipeline SHALL run on a clean GitHub-hosted runner: the linter;
the message contract checks; the vulnerability scan; all tests under the race detector; strict OpenSpec validation; a
secret scan of the git history. It SHALL fail when any of them fails and SHALL NOT call a model provider or
Telegram. A push to `master` SHALL run none of them: its commit is the one its merge group checked.

#### Scenario: Pipeline: passing push is green
- **WHEN** a pull request that satisfies every check is added to the merge queue, and the queue pushes its commit to
  `master`
- **THEN** the run of the merge group is green and its log shows each check executed, and the run of the push shows
  the job `check` skipped

### Requirement: A green master is deployed and verified
For a push of commit `H` to `master`, and only while `H` is the head of `master`, the pipeline SHALL deploy it by
running `duq deploy H` on the production server, and SHALL verify there that `GET /health` and
`GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The deployment SHALL be the first step of the
job `release`, after the checkout. The run SHALL fail when a step or a verification fails. Deployments SHALL NOT
overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** the merge queue pushes a commit with hash `H` to `master`, and it is still the head of `master`
- **THEN** the step `Deploy` of the job `release` is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

### Requirement: The pipeline checks a merge group
The pipeline SHALL run for the event `merge_group` every check of the job `check`, on the commit of the group, the
message contract checked against the group's base, `merge_group.base_sha`. After every check passes, a merge group of
this repository SHALL publish the image of its commit; it SHALL deploy nothing. The workflow `environment` SHALL NOT
run for a branch `gh-readonly-queue/**`.

#### Scenario: Pipeline: A merge group is checked and published, and not deployed
- **GIVEN** a merge queue on `master` that requires the check `check`
- **WHEN** a pull request is added to the queue
- **THEN** a run of the event `merge_group` runs the job `check` on the commit `H` of the branch
  `gh-readonly-queue/master/…`, its step `Publish` pushes `ghcr.io/duq-ecosystem/duq:H`, the job `release` is
  skipped, and the check is reported on that commit
- **AND** no run of the workflow `environment` exists for that branch, and the push of `H` to `master` that the
  queue then makes starts the run that deploys `H`

### Requirement: A pull request reaches master through a merge queue

A pull request SHALL reach `master` only through the merge queue, merged by rebase once the required checks pass on
its merge group. The job `analysis` SHALL run the analysis of SonarQube Cloud of every pull request of a branch of
this repository and of every push to `master`, and fail when the quality gate fails. The analysis of a push SHALL
read the coverage of the run of its merge group. A pull request of a fork SHALL NOT be analysed.

#### Scenario: Pipeline: A pull request is analysed by the pipeline

- **WHEN** a pull request of a branch of this repository is opened or pushed to
- **THEN** its job `analysis` runs the analysis and ends as the quality gate does, and the pull request shows the
  analysis of SonarQube Cloud

#### Scenario: Pipeline: A pull request reaches master through the queue

- **WHEN** a pull request whose checks passed is added to the merge queue while `master` has moved since its branch
  was cut
- **THEN** it is merged into `master` by rebase without its branch being updated by hand, after the required checks
  passed on its merge group

#### Scenario: Pipeline: Master is analysed with the coverage of its merge group

- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `analysis` of that push downloads the artifact `coverage` of the run of the event `merge_group`
  of that commit, and ends as the quality gate does

#### Scenario: Pipeline: A pull request of a fork is not analysed

- **WHEN** a pull request whose branch is of another repository is opened
- **THEN** its job `analysis` is skipped and its job `check` runs

### Requirement: The pipeline runs in a prepared environment
The pipeline SHALL run its checks and tests in the image `ghcr.io/duq-ecosystem/duq-ci`, built by
`build/ci/Dockerfile` from the builder image of `Dockerfile`. It SHALL hold that Go toolchain and use no other; the
tools of `tools/*/go.mod` as binaries; the OpenSpec CLI; the Docker CLI with Compose; and the module and build caches
of this module, filled by the commands the steps run, the coverage of the step `Tests` included.

#### Scenario: Pipeline: an ordinary push installs nothing
- **WHEN** a commit that changes none of the inputs of the CI environment image is pushed to the branch of a pull
  request
- **THEN** the log of the run of the pull request shows the CI environment image pulled by digest and no download or
  compilation of a Go toolchain, a development tool or the OpenSpec CLI

### Requirement: A branch builds the CI environment image
Every push to a branch other than `master` SHALL build the CI environment image from the files of that branch and
push it under the tag of its inputs, in place of an earlier image of that tag. The build SHALL reuse every layer of
the cache `ghcr.io/duq-ecosystem/duq-ci-cache` whose instruction and inputs are unchanged, and SHALL then write the
layers of every stage of `build/ci/Dockerfile` to that cache.

#### Scenario: Pipeline: a branch that changes a dependency builds the image
- **WHEN** a commit that changes `go.sum` is pushed to a branch other than `master`
- **THEN** the workflow `environment` pushes the image tagged with the hash of the inputs
- **AND** the later run of the merge group of that change finds the image and builds none

#### Scenario: Pipeline: a dependency change rebuilds only the last stage
- **WHEN** a commit that changes only `go.mod` and `go.sum` is pushed to a branch other than `master`, after an
  earlier build wrote the cache
- **THEN** the log of the step `Build and push` shows the cache `ghcr.io/duq-ecosystem/duq-ci-cache` imported, every
  step of the stages `dist`, `go`, `tools`, `openspec` and `base` as `CACHED`, and the cache exported to the registry

#### Scenario: Pipeline: a branch that changes a copied file builds the image anew
- **WHEN** a commit that changes a file the stage `warm` copies and no input of the image is pushed to a branch other
  than `master`
- **THEN** the log of the step `Build and push` shows the steps of the stage `warm` run, not `CACHED`, and the image
  pushed under the tag of the inputs

#### Scenario: Pipeline: a branch that changes no copied file builds nothing anew
- **WHEN** a commit that changes only files under `openspec/` is pushed to a branch other than `master`, after an
  earlier build of the same code wrote the cache
- **THEN** the log of the step `Build and push` shows every step of the stage `warm` as `CACHED`

### Requirement: Deployment takes a commit of master only
`duq deploy <hash>` SHALL write `duq: not a commit hash` to standard error and exit with code 2, changing nothing,
unless its only argument is 40 lowercase hexadecimal characters. It SHALL exit with a non-zero code, changing nothing
in the install directory, when the image of that commit cannot be pulled: an image is published under a commit hash
only for the commit of a merge group of `master` whose checks passed.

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

## REMOVED Requirements

### Requirement: Image is published from master
**Reason**: The image of a commit is published by the run of its merge group, the one run that checks it; the push
to `master` builds and publishes nothing.
**Migration**: `The image of a commit is published by its merge group`, below.

### Requirement: A push to master reaches production within two minutes
**Reason**: A push to `master` runs no check and needs no environment image; its second scenario, a push without
its environment image, describes a state that no longer exists.
**Migration**: `A push to master deploys within two minutes`, below.

### Requirement: The limit of the checks stops no deployment
**Reason**: A push to `master` runs no check, so no limit of the checks stands before the deployment.
**Migration**: `A deployment is safe to repeat`, below, keeps its second sentence and scenario.

## ADDED Requirements

### Requirement: The image of a commit is published by its merge group
After every check passes on a merge group of this repository, its run SHALL push the image it built before the tests
to `ghcr.io/duq-ecosystem/duq` under one tag, the full commit hash. The image SHALL contain both programs,
`/usr/local/bin/duq` and `/usr/local/bin/duq-node`, built for `linux/amd64` with the commit hash as their revision.
Nothing SHALL be pushed from a pull request, from a push or from a run with a failed check. Only a release SHALL move
the tag `latest`.

#### Scenario: Pipeline: a green merge group publishes the image
- **WHEN** the checks of the merge group of the commit `H` pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials before `H` is the head of `master`

### Requirement: A push to master deploys within two minutes
The pipeline of a push to `master` SHALL be the job `release`, of plain sequential steps, and the job `analysis`
beside it. The job `release` SHALL be stopped and fail the moment it has run for two minutes, counted from the moment
a runner took it. It SHALL build no image: it deploys the image the merge group of its commit published.

#### Scenario: Pipeline: a push to master is deployed within the limit
- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `release`, the deployment included, completes within two minutes of the moment a runner took it

### Requirement: A deployment is safe to repeat
A deployment SHALL be safe to repeat: one that is stopped leaves each file of the installation whole, the old one or
the new one, and the next deployment, of that commit or of a later one, SHALL bring the installation to its commit.

#### Scenario: Pipeline: A deployment run again leaves production on its commit
- **GIVEN** a run of `master` whose job `release` deployed the commit `H`
- **WHEN** that job is run again
- **THEN** its step `Deploy` ends green, and `GET /health` and `GET /nodes/<name>` of production answer with `H`
