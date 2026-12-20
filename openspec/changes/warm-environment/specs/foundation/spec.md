## MODIFIED Requirements

### Requirement: A branch builds the CI environment image
Every push to a branch other than `master` SHALL build the CI environment image from the files of that branch and
push it under the tag of its inputs, in place of an earlier image of that tag. The build SHALL reuse every layer of
the cache `ghcr.io/duq-ecosystem/duq-ci-cache` whose instruction and inputs are unchanged, and SHALL then write the
layers of every stage of `build/ci/Dockerfile` to that cache.

#### Scenario: Pipeline: a branch that changes a dependency builds the image
- **WHEN** a commit that changes `go.sum` is pushed to a branch other than `master`
- **THEN** the workflow `environment` pushes the image tagged with the hash of the inputs
- **AND** the later push of that change to `master` finds the image and builds none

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
