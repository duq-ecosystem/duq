## ADDED Requirements

### Requirement: The pipeline holds the Go guidelines

The pipeline SHALL fail on an issue of any linter of the list in the design's D-1, with no exclusion for the whole
repository but those the linter configuration states with their reason. A unit test SHALL run in parallel with the
others and SHALL import no adapter of a port: it uses the in-memory implementation of the package `<port>test`.

#### Scenario: Pipeline: The linter reports nothing

- **WHEN** the linter runs on the repository with the linters of D-1 enabled
- **THEN** it reports `0 issues.`

#### Scenario: Pipeline: The tests of the application import no adapter

- **WHEN** the linter runs
- **THEN** its import rule refuses a test of `internal/agent` that imports a package below `internal/channel`,
  `internal/engine`, `internal/journal`, `internal/identity` or `internal/secrets` other than a `<port>test` package

