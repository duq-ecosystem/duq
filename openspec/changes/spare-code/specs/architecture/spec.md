## ADDED Requirements

### Requirement: A suppression of the linter is kept only where the code needs it

A suppression of the linter SHALL stay in the working code only where the code cannot be written so that the linter
does not report it, and SHALL say what its line does. An error SHALL NOT be turned into a text for the user wider than
the failure the text names.

#### Scenario: Pipeline: The linter reports a suppression that suppresses nothing

- **WHEN** the pipeline runs the linter on the working code
- **THEN** it passes, with `nolintlint` reporting every suppression that suppresses nothing
