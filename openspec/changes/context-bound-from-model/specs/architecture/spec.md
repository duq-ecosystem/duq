## MODIFIED Requirements

### Requirement: The table of models is read by one package
`internal/models` SHALL declare `Level` with `Default`, `Cheap` and `Strong`; `Window`; `Table`, with `Levels`, the
model of every adapter for each level, and `Windows`, the window of a model by its name; `Load`, which reads the
embedded `models.json`; and `Table.Check`, which, given adapters' names, fails unless every level names a model for
exactly those adapters. `cmd/duq` SHALL call `Check` with the names of the registry of engine adapters.

#### Scenario: Pipeline: The shipped table passes the check of the registered adapters
- **WHEN** the core's function is called with a complete environment and a database that answers
- **THEN** it does not end with an error of `models.json`

## ADDED Requirements

### Requirement: The table of models states the window of a model
`models.json` SHALL hold the levels under `levels` and, under `windows`, by the model's name, `context`, the context
window, and `output`, the longest answer, in tokens as the provider's documentation publishes them, for every model
of an engine adapter whose request is bounded by them. No other place SHALL state a fact of a model.

#### Scenario: Pipeline: The shipped table gives every engine its measure
- **WHEN** the core reads the measure of each registered engine adapter from the shipped table of models
- **THEN** none fails
