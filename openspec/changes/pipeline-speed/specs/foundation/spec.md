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

### Requirement: A push is checked, published and deployed within 60 seconds
A pipeline run of a push to `master` that changes none of the inputs of the CI environment image SHALL complete,
every check, the publication of the image and the deployment included, within 60 seconds of the run's creation.

#### Scenario: Pipeline: an ordinary push completes within 60 seconds
- **WHEN** a commit that changes none of the inputs of the CI environment image is pushed to `master`
- **THEN** the run's completion time is at most 60 seconds after its creation time
- **AND** the run's log shows each check executed

## MODIFIED Requirements

### Requirement: Image is built before the tests
Before the stack tests the pipeline SHALL build the image of the commit, tagged with the full commit hash, with the
CI environment image as the builder of `Dockerfile`. The stack tests SHALL use that image and build none.

#### Scenario: Pipeline: image is built before the tests
- **WHEN** the pipeline runs on a commit with hash `H`
- **THEN** its log of the step `Build the image of the commit, and Tests` shows `ghcr.io/duq-ecosystem/duq:H` built
  before the output of the stack tests
