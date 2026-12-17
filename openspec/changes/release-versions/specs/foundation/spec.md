## MODIFIED Requirements

### Requirement: Image is published from master
After every check passes on a push to `master`, the pipeline SHALL push the image it built before the tests to
`ghcr.io/duq-ecosystem/duq` under one tag, the full commit hash. The image SHALL contain both programs,
`/usr/local/bin/duq` and `/usr/local/bin/duq-node`, built for `linux/amd64` with the commit hash as their revision.
Nothing SHALL be pushed from a pull request or from a run with a failed check. A push to `master` SHALL NOT move the tag
`latest`.

#### Scenario: Pipeline: push to master publishes the image
- **WHEN** a commit with hash `H` is pushed to `master` and its checks pass
- **THEN** `ghcr.io/duq-ecosystem/duq:H` can be pulled without credentials

#### Scenario: Pipeline: push to master leaves latest on the release
- **WHEN** a commit with hash `H` that no release tags is pushed to `master` and its checks pass
- **THEN** the digest of `ghcr.io/duq-ecosystem/duq:latest` is that of the latest release, not that of `H`

## ADDED Requirements

### Requirement: A version tag publishes a release
A version SHALL be four non-negative decimal integers joined by dots, `major.minor.patch.fix`; a tag of another name
SHALL run nothing. The push of a version tag on a commit `H` whose image `ghcr.io/duq-ecosystem/duq:H` is published
SHALL give that image the tags `<version>` and `latest` without rebuilding it, then create the GitHub release of the
tag, titled with the version, with generated notes, marked as the latest release.

#### Scenario: Pipeline: the tag 0.0.0.0 publishes the first release
- **WHEN** the tag `0.0.0.0` is pushed on the head `H` of `master` after its pipeline is green
- **THEN** the run of the workflow `release` is green
- **AND** `ghcr.io/duq-ecosystem/duq:0.0.0.0` and `ghcr.io/duq-ecosystem/duq:latest` can be pulled without credentials
  and have the digest of `ghcr.io/duq-ecosystem/duq:H`
- **AND** the repository has the GitHub release `0.0.0.0`, marked as the latest release

### Requirement: A release needs the published image of its commit
When the image `ghcr.io/duq-ecosystem/duq:H` of the tagged commit `H` is not published, because `H` is not on
`master`, its pipeline failed or it has not published yet, the run of the workflow `release` SHALL fail, tagging no
image and creating no GitHub release.

#### Scenario: Pipeline: a tag on a commit without a published image releases nothing
- **WHEN** a version tag is pushed on the commit `C` of a branch other than `master`
- **THEN** the run of the workflow `release` fails
- **AND** the registry has no tag of that version and the repository has no GitHub release of it

### Requirement: The install command installs the latest release
The install command of `README.md` SHALL install the image `ghcr.io/duq-ecosystem/duq:latest`, the latest release.
`SECURITY.md` SHALL state that only the latest release is supported.

#### Scenario: The install command installs release 0.0.0.0
- **GIVEN** the release `0.0.0.0` of the commit `H` is the latest release
- **WHEN** the install command of `README.md` is run as root on the production server
- **THEN** `GET /health` reports `"version":"H"`
