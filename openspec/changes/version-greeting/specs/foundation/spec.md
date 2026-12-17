## MODIFIED Requirements

### Requirement: A new version publishes a release
After the job `check` of a push of the commit `H` to `master` is green, the pipeline SHALL read the version of `H`. When
the repository has no tag of that version, it SHALL give the image `ghcr.io/duq-ecosystem/duq:H` the tags `<version>`
and `latest` without rebuilding it, then create the GitHub release of that version on `H`, with its tag, titled with
the version, with the text of `internal/version/notes/<version>.md` of `H` as its notes, marked as the latest release.

#### Scenario: Pipeline: the release of 0.1.0.0 shows its notes
- **WHEN** the commit `H` whose `internal/version/VERSION` holds `0.1.0.0` is pushed to `master` and its checks pass
- **THEN** the GitHub release `0.1.0.0` on `H` is marked as the latest release, and its notes are the text of
  `internal/version/notes/0.1.0.0.md` of `H`
- **AND** `ghcr.io/duq-ecosystem/duq:0.1.0.0` and `ghcr.io/duq-ecosystem/duq:latest` have the digest of
  `ghcr.io/duq-ecosystem/duq:H`
