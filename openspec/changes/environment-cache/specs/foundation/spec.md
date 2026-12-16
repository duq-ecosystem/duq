## MODIFIED Requirements

### Requirement: The CI environment image is named by its inputs
The tag of the CI environment image SHALL be the hash of its inputs: `Dockerfile`, `build/ci/Dockerfile`,
`build/ci/Dockerfile.dockerignore`, `go.mod`, `go.sum`, `tools/*/go.mod` and `tools/*/go.sum`. A run SHALL use the
image by the digest it resolves from that tag. When the registry has no image with that tag, a run of a pull request
SHALL build it, reusing the layers of the cache `ghcr.io/duq-ecosystem/duq-ci-cache`, and use it without pushing it or
writing the cache.

#### Scenario: Pipeline: a pull request that changes the environment builds its own
- **WHEN** a pull request changes an input of the CI environment image
- **THEN** its run builds `ghcr.io/duq-ecosystem/duq-ci:<hash of the inputs>`, loads it, and runs every check in it

#### Scenario: Pipeline: a pull request reads the environment cache
- **WHEN** a run of a pull request builds the CI environment image
- **THEN** the log of its step `Environment` shows the cache `ghcr.io/duq-ecosystem/duq-ci-cache` imported and no
  cache exported

### Requirement: A branch builds the CI environment image
A push to a branch other than `master` that changes an input of the CI environment image SHALL build the image of
those inputs and push it, unless it exists. The build SHALL reuse every layer of the cache
`ghcr.io/duq-ecosystem/duq-ci-cache` whose instruction and inputs are unchanged, and SHALL then write the layers of
every stage of `build/ci/Dockerfile` to that cache.

#### Scenario: Pipeline: a branch that changes a dependency builds the image
- **WHEN** a commit that changes `go.sum` is pushed to a branch other than `master`
- **THEN** the workflow `environment` pushes the image tagged with the hash of the inputs
- **AND** the later push of that change to `master` finds the image and builds none

#### Scenario: Pipeline: a dependency change rebuilds only the last stage
- **WHEN** a commit that changes only `go.mod` and `go.sum` is pushed to a branch other than `master`, after an
  earlier build wrote the cache
- **THEN** the log of the step `Build and push` shows the cache `ghcr.io/duq-ecosystem/duq-ci-cache` imported, every
  step of the stages `dist`, `go`, `tools`, `openspec` and `base` as `CACHED`, and the cache exported to the registry
