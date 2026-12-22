## ADDED Requirements

### Requirement: A value whose type is known is not passed as any

The working code SHALL give a value the type it has: `any` SHALL appear only as the constraint of a type parameter,
in a signature a library dictates, and as a JSON value of no known shape. The field a configuration error is named
by SHALL be given as a pointer of the field's type, the registry's answer SHALL be read into the type its caller
names, and an event of a turn SHALL be written and folded with the data of the type its type of event carries.

#### Scenario: Pipeline: A configuration error names its variable as before

- **WHEN** a program is started with a value of a variable it refuses
- **THEN** the error begins with the name of that variable, as before the change

#### Scenario: Pipeline: The registry is searched and read as before

- **WHEN** the registry is searched for words and asked for a server by its name
- **THEN** the entries are the active servers of its answer, and an answer that is not 200 is the error
  `the registry answered <status>`, as before the change

#### Scenario: Pipeline: A turn is folded from the journal as before

- **WHEN** the core starts on a journal that holds the events of finished and of open turns
- **THEN** the state it folds and the events it appends next have the types and the data they had before the change
