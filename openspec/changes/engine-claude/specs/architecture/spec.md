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
