## ADDED Requirements

### Requirement: Image is built before the tests
Before the tests the pipeline SHALL build the image of the commit, tagged with the full commit hash. The stack tests
SHALL use that image and build none.

#### Scenario: Pipeline: image is built before the tests
- **WHEN** the pipeline runs on a commit with hash `H`
- **THEN** its log shows the step `Build the image of the commit` building `ghcr.io/duq-ecosystem/duq:H` before the
  step `Tests`

## MODIFIED Requirements

### Requirement: Image is published from master
After every check passes on a push to `master`, the pipeline SHALL push the image it built before the tests to
`ghcr.io/duq-ecosystem/duq` under two tags: the full commit hash and `latest`. The image SHALL contain both programs,
`/usr/local/bin/duq` and `/usr/local/bin/duq-node`, built for `linux/amd64` with the commit hash as their revision.
Nothing SHALL be pushed from a pull request or from a run with a failed check.

#### Scenario: Pipeline: push to master publishes the image
- **WHEN** a commit with hash `H` is pushed to `master` and its checks pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials
