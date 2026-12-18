## MODIFIED Requirements

### Requirement: What a sign-in obtains is kept in the database
A key or a token that the sign-in of an engine hands to Duq SHALL be kept sealed in the table `secrets` of the core's
database, under `engine/<adapter name>`, and nowhere else: not in a file and not in `.env`. A runtime that signs in by itself and keeps its own
sign-in files keeps them in the engine's directory.

#### Scenario: Sign-in survives a new engine directory
- **GIVEN** an engine whose sign-in hands Duq a key or a token, signed in
- **WHEN** the engine's directory is emptied and `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login without a database fails
- **GIVEN** an engine whose sign-in hands Duq a key or a token, and a database address nothing listens at
- **WHEN** `duq login` runs
- **THEN** it exits with a non-zero status and its error names `DUQ_POSTGRES_DSN`
