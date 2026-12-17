## MODIFIED Requirements

### Requirement: A new version publishes a release
After the job `check` of a push of the commit `H` to `master` is green, the pipeline SHALL read the version of `H`. When
the repository has no tag of that version, it SHALL give the image `ghcr.io/duq-ecosystem/duq:H` the tags `<version>`
and `latest` without rebuilding it, then create the GitHub release of that version on `H`, with its tag, titled with
the version, with the text of `internal/version/notes/<version>.md` of `H` as its notes, marked as the latest release.

#### Scenario: Pipeline: the merge of version 0.0.0.0 publishes the first release with its notes
- **WHEN** the commit `H` whose `internal/version/VERSION` holds `0.0.0.0` is pushed to `master` and its checks pass
- **THEN** the job `release` of its pipeline is green
- **AND** `ghcr.io/duq-ecosystem/duq:0.0.0.0` and `ghcr.io/duq-ecosystem/duq:latest` can be pulled without credentials
  and have the digest of `ghcr.io/duq-ecosystem/duq:H`
- **AND** the repository has the tag `0.0.0.0` on `H` and the GitHub release `0.0.0.0`, marked as the latest release,
  whose notes are the text of `internal/version/notes/0.0.0.0.md` of `H`
