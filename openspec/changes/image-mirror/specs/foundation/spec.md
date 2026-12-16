## ADDED Requirements

### Requirement: Upstream images come from the project's registry
Every image of Docker Hub that a build, the stack or the pipeline uses SHALL be named as its copy
`ghcr.io/duq-ecosystem/mirror/<name on Docker Hub>:<tag>@sha256:<digest of the original>`. A push to a branch that
names a copy the registry lacks SHALL make it from Docker Hub with the digest unchanged. A run of the pipeline of
`master` SHALL pull no image from Docker Hub.

#### Scenario: Pipeline: a branch copies an image the registry lacks
- **WHEN** a commit that names a copy the registry lacks is pushed to a branch other than `master`
- **THEN** the workflow `environment` creates the copy, and the copy is found by the digest of the original

#### Scenario: Pipeline: master asks Docker Hub for nothing
- **WHEN** a commit is pushed to `master`
- **THEN** every image its run pulls is of `ghcr.io` or `gcr.io`

#### Scenario: An installation runs the copies
- **WHEN** Duq is installed or upgraded
- **THEN** its Postgres and NATS containers run images of `ghcr.io/duq-ecosystem/mirror`
