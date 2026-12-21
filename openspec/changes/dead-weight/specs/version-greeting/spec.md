## ADDED Requirements

### Requirement: Every version has its file of notes
Every version SHALL have one file of notes, `internal/version/notes/<version>.md`, that tells a user what the version
brought. The programs SHALL carry the notes of every version. A version without its notes, or a file of notes not
named by a version, SHALL fail the pipeline before anything is published.

#### Scenario: Pipeline: A version without its notes fails the tests
- **WHEN** a pull request writes `0.2.0.0` into `internal/version/VERSION` and adds no
  `internal/version/notes/0.2.0.0.md`
- **THEN** the step `Tests` of its pipeline fails with `version 0.2.0.0 has no notes`

#### Scenario: Pipeline: A file of notes not named by a version fails the tests
- **WHEN** a pull request adds `internal/version/notes/next.md`
- **THEN** the step `Tests` of its pipeline fails with `version "next" is not major.minor.patch.fix`

### Requirement: The notes of 0.0.0.0 promise no sign-in in the chat
`internal/version/notes/0.0.0.0.md` SHALL hold no line that says the engine is signed in in the chat, since the engine
is signed in on the installer's terminal.

#### Scenario: The greeting of 0.0.0.0 does not ask for a sign-in in the chat
- **GIVEN** the production installation, whose journal holds no input with the origin `version:0.0.0.0`
- **WHEN** the pipeline deploys the commit whose `internal/version/VERSION` holds `0.0.0.0`
- **THEN** the greeting the owner receives in Telegram does not say that the engine is signed in in the chat

## REMOVED Requirements

### Requirement: Every version has its notes

**Reason**: its scenario demanded that a test read the files of `internal/version` from disk and name the missing
file; the code that reads the notes already fails on a version without them.

**Migration**: the requirement `Every version has its file of notes` keeps its text; its scenarios name the errors of
`NotesSince`, which `TestNotesSinceGivesTheNotesOfTheCurrentVersion` returns in the step `Tests`.

### Requirement: The notes of 0.0.0.0 do not promise a sign-in in the chat

**Reason**: its scenario `Pipeline: No line of the notes signs the engine in in the chat` demanded a test of the wording
of a published file, and the requirement held a copy of that file's lines.

**Migration**: the requirement `The notes of 0.0.0.0 promise no sign-in in the chat` keeps the rule and the scenario of
the production installation; the lines are those of `internal/version/notes/0.0.0.0.md`.
