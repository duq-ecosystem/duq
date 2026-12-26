## MODIFIED Requirements

### Requirement: input-types is built of these packages
The capability SHALL have no package of its own. The intake of an input and the declarative `kinds` table (`internal/agent/events.go`), one entry per kind (`message`, `talk`, `approval`, `command`, `version`, `notice`, `signal`, `trigger`), SHALL lie in `internal/agent`, the application, and an input SHALL be kept through the port `journal.Journal` alone. No channel adapter and no other package SHALL append an `input.received`. The capability SHALL read no variable and use no library.

#### Scenario: Pipeline: Only the application appends to the journal
- **WHEN** the linter checks a file of a channel adapter that imports `internal/journal`
- **THEN** it fails
