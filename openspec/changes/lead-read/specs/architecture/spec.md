## ADDED Requirements

### Requirement: No variable of a configuration struct is skipped

The reader of a configuration struct SHALL refuse, with an error that names the field, a struct that holds an
unexported field tagged `env`, or an unexported struct field that holds such a field at any depth. No field tagged
`env` SHALL be skipped without an error.

#### Scenario: Pipeline: A variable the reader cannot reach refuses its struct

- **WHEN** a configuration struct holding an unexported struct field whose field is tagged `env` is read
- **THEN** the reader ends with an error that names the unexported field, and reads nothing

#### Scenario: Pipeline: A variable of a nested struct that does not parse is named

- **WHEN** a configuration struct holding an exported, named (not embedded) struct field whose variable has a value
  that does not parse is read
- **THEN** the reader ends with an error that starts with the name of that variable

### Requirement: A function of the connectors' manager and of the installer has one duty and one result

`Manager.connector` SHALL return one resolution of a server and an error; `manager.New` SHALL take one value of its
dependencies and the manager's configuration; the sign-in of a connector SHALL be bounded by one function and told by
another; the installer's `configure` SHALL return one value, and the reading of the stack's three statuses SHALL be a
function apart from the acts that follow them. No text, timing, question or exit status SHALL change.

#### Scenario: Pipeline: A server that stalls its sign-in is told in time

- **WHEN** a server gives no link of its sign-in within the sign-in's start
- **THEN** the request that connects it is answered that its sign-in did not start in time, as before the change

#### Scenario: Pipeline: A kept credential is not asked

- **WHEN** the store of secrets keeps a credential of the default channel the platform accepts
- **THEN** the installer asks no credential and hands none to the core, as before the change
