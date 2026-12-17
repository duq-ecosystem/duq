## MODIFIED Requirements

### Requirement: Image is published from master
After every check passes on a push to `master`, the pipeline SHALL push the image it built before the tests to
`ghcr.io/duq-ecosystem/duq` under one tag, the full commit hash. The image SHALL contain both programs,
`/usr/local/bin/duq` and `/usr/local/bin/duq-node`, built for `linux/amd64` with the commit hash as their revision.
Nothing SHALL be pushed from a pull request or from a run with a failed check. Only a release SHALL move the tag
`latest`.

#### Scenario: Pipeline: push to master publishes the image
- **WHEN** a commit with hash `H` is pushed to `master` and its checks pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials

## ADDED Requirements

### Requirement: The version is one file of the source
The file `internal/version/VERSION` SHALL hold the version of the source: four non-negative decimal integers joined by
dots, `major.minor.patch.fix`, followed by one newline. A file of another form SHALL fail the pipeline before anything
is published.

#### Scenario: Pipeline: a malformed version fails the pipeline
- **WHEN** a pull request writes `0.1.0` into `internal/version/VERSION`
- **THEN** the step `Tests` of its pipeline fails, naming the file

### Requirement: A new version publishes a release
After the job `check` of a push of the commit `H` to `master` is green, the pipeline SHALL read the version of `H`. When
the repository has no tag of that version, it SHALL give the image `ghcr.io/duq-ecosystem/duq:H` the tags `<version>`
and `latest` without rebuilding it, then create the GitHub release of that version on `H`, with its tag, titled with
the version, with generated notes, marked as the latest release.

#### Scenario: Pipeline: the merge of version 0.0.0.0 publishes the first release
- **WHEN** the commit `H` whose `internal/version/VERSION` holds `0.0.0.0` is pushed to `master` and its checks pass
- **THEN** the job `release` of its pipeline is green
- **AND** `ghcr.io/duq-ecosystem/duq:0.0.0.0` and `ghcr.io/duq-ecosystem/duq:latest` can be pulled without credentials
  and have the digest of `ghcr.io/duq-ecosystem/duq:H`
- **AND** the repository has the tag `0.0.0.0` on `H` and the GitHub release `0.0.0.0`, marked as the latest release

### Requirement: A released version is not released again
When the repository has the tag of the version of the commit `H` pushed to `master`, the pipeline SHALL tag no image
and create no release.

#### Scenario: Pipeline: a push with a released version leaves the release
- **GIVEN** the release `0.0.0.0` of the commit `H`
- **WHEN** a commit `K` whose `internal/version/VERSION` still holds `0.0.0.0` is pushed to `master` and its checks pass
- **THEN** the job `release` of its pipeline is green and prints `release 0.0.0.0 exists`
- **AND** the tag `0.0.0.0` is on `H`, and the digest of `ghcr.io/duq-ecosystem/duq:latest` is that of
  `ghcr.io/duq-ecosystem/duq:H`

#### Scenario: Pipeline: a pull request releases nothing
- **WHEN** a pull request writes a version that has no release into `internal/version/VERSION` and its checks pass
- **THEN** its pipeline runs no job `release`, and the repository has no tag of that version

### Requirement: The install command installs the latest release
The install command of `README.md` SHALL install the image `ghcr.io/duq-ecosystem/duq:latest`, the latest release.
`SECURITY.md` SHALL state that only the latest release is supported.

#### Scenario: The install command installs release 0.0.0.0
- **GIVEN** the release `0.0.0.0` of the commit `H` is the latest release
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** `GET /health` reports `"version":"H"`
