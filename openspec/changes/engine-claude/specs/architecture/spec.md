## ADDED Requirements

### Requirement: Models are named by level in one table
The file `models.json` SHALL be the only place that names a model: for each of the levels `default`, `cheap` and
`strong` it names the model of every engine adapter. The core SHALL make every call on the model of the level
`default` of its engine, and SHALL read no model from its environment.

#### Scenario: Table names a model of every level for every adapter
- **WHEN** the table is read
- **THEN** each of the levels `default`, `cheap` and `strong` names a model for every registered engine adapter, and
  the table has no other level and no other adapter

#### Scenario: Core calls the model of the default level
- **GIVEN** a running core
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: ` and the model the table names for the level `default` of the core's engine

#### Scenario: Model of the environment is not read
- **GIVEN** a core started with `DUQ_ENGINE_MODEL=m-1` in its environment
- **WHEN** the owner sends `!model`
- **THEN** the answer is `echo: ` and the model of the table

### Requirement: What a sign-in obtains is kept in the database
A key or a token that the sign-in of an engine hands to Duq SHALL be kept in the table `credentials` of the core's
database and nowhere else: not in a file and not in `.env`. A runtime that signs in by itself and keeps its own
sign-in files keeps them in the engine's directory.

#### Scenario: Sign-in survives a new engine directory
- **GIVEN** an engine whose sign-in hands Duq a key or a token, signed in
- **WHEN** the engine's directory is emptied and `duq login --status` runs
- **THEN** it exits with 0

#### Scenario: Login without a database fails
- **GIVEN** an engine whose sign-in hands Duq a key or a token, and a database address nothing listens at
- **WHEN** `duq login` runs
- **THEN** it exits with a non-zero status and its error names `DUQ_POSTGRES_DSN`
