## ADDED Requirements

### Requirement: The pipeline runs in a prepared environment
The pipeline SHALL run its checks and tests in the image `ghcr.io/duq-ecosystem/duq-ci`, built by
`build/ci/Dockerfile` from the builder image of `Dockerfile`. It SHALL hold that Go toolchain and use no other; the
tools of `tools/*/go.mod` as binaries; the OpenSpec CLI; the Docker CLI with Compose; and the module and build caches
of this module.

#### Scenario: Pipeline: an ordinary push installs nothing
- **WHEN** a commit that changes none of the inputs of the CI environment image is pushed to `master`
- **THEN** the run's log shows the CI environment image pulled by digest and no download or compilation of a Go
  toolchain, a development tool or the OpenSpec CLI

### Requirement: The CI environment image is named by its inputs
The tag of the CI environment image SHALL be the hash of its inputs: `Dockerfile`, `build/ci/Dockerfile`,
`build/ci/Dockerfile.dockerignore`, `go.mod`, `go.sum`, `tools/*/go.mod` and `tools/*/go.sum`. A run SHALL use the
image by the digest it resolves from that tag. When the registry has no image with that tag, the run SHALL build it
and use it, and a run of a push to `master` SHALL push it.

#### Scenario: Pipeline: a push that changes the environment builds it
- **WHEN** a commit that changes an input of the CI environment image is pushed to `master`
- **THEN** the run builds `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>`, pushes it, and runs every check in it

### Requirement: The pipeline fails when it grows slow
The pipeline SHALL be plain sequential steps of one job. Its last step SHALL fail the run when the time from the
start of the job on its runner to that step exceeds 120 seconds; the time a run waits for a runner is not counted. A run that built the CI environment image SHALL NOT be measured.

#### Scenario: Pipeline: an ordinary push stays within the limit
- **WHEN** a commit that changes none of the inputs of the CI environment image is pushed to `master`
- **THEN** the step `Duration` prints the seconds the job took and the limit of 120 seconds
- **AND** the run succeeds

#### Scenario: Pipeline: a run that built the environment image is not measured
- **WHEN** a commit that changes an input of the CI environment image is pushed to `master`
- **THEN** the step `Duration` is skipped

## MODIFIED Requirements

### Requirement: Image is published from master
After every check passes on a push to `master`, the pipeline SHALL push the image it built before the tests to
`ghcr.io/duq-ecosystem/duq` under two tags, the full commit hash and `latest`, with one push of the repository. The
image SHALL contain both programs, `/usr/local/bin/duq` and `/usr/local/bin/duq-node`, built for `linux/amd64` with the
commit hash as their revision. Nothing SHALL be pushed from a pull request or from a run with a failed check.

#### Scenario: Pipeline: push to master publishes the image
- **WHEN** a commit with hash `H` is pushed to `master` and its checks pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials

### Requirement: Master is deployed and verified
After the image of commit `H` is published, and only while `H` is the head of `master`, the pipeline SHALL deploy it
to the production server by running the install script of `H` there with that image, and SHALL verify there that
`GET /health` and `GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The deployment SHALL be the last
step of the job that checks and publishes `H`. The run SHALL fail when a step or a verification fails. Deployments
SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the run's deployment step is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

#### Scenario: Pipeline: deployment key runs nothing but a deployment
- **WHEN** the deployment step connects to the production server with the deployment key and asks for the command `id`
- **THEN** the connection ends with a non-zero exit code and standard error equal to `deploy: not a commit hash`
