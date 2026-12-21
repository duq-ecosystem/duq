## ADDED Requirements

### Requirement: The version is the one file of the source
The file `internal/version/VERSION` SHALL hold the version of the source: four non-negative decimal integers joined by
dots, `major.minor.patch.fix`. A version of another form SHALL fail the pipeline before anything is published.

#### Scenario: Pipeline: A version of three parts fails the tests
- **WHEN** a pull request writes `0.1.0` into `internal/version/VERSION`
- **THEN** the step `Tests` of its pipeline fails with an error of `NotesSince` that names `0.1.0`

## REMOVED Requirements

### Requirement: The version is one file of the source

**Reason**: its scenario `Pipeline: a malformed version fails the pipeline` demanded a test that matched the file's
text against a copy of its form; the code that reads the version already fails on one of another form.

**Migration**: the requirement `The version is the one file of the source` keeps the form; its scenario names the
failure of `NotesSince`, which `TestNotesSinceGivesTheNotesOfTheCurrentVersion` returns in the step `Tests`.
