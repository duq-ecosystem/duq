## MODIFIED Requirements

### Requirement: The runtime's sign-in is kept with the runtime
What the sign-in of an engine with a runtime hands to Duq SHALL be kept in the file `credential` of the engine's
directory, readable by its owner only, and not in the database. `duq login` for such an engine SHALL read neither
`DUQ_POSTGRES_DSN` nor `DUQ_STORE_KEY`.

#### Scenario: Pipeline: The kept token is a file only its owner reads
- **GIVEN** an empty engine directory
- **WHEN** a token `T` is saved, loaded, removed and loaded again
- **THEN** after the save the file `credential` has the mode 0600, the first load returns `T`, and the second reports
  that nothing is kept

#### Scenario: Pipeline: The sign-in of a runtime needs no database
- **GIVEN** `DUQ_ENGINE=claude` with its runtime's variables, and neither `DUQ_POSTGRES_DSN` nor `DUQ_STORE_KEY`
- **WHEN** `duq login --status` runs with an empty engine directory
- **THEN** it exits with 3 and prints nothing to standard error
