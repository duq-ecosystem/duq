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

### Requirement: A port holds none of its adapter's protocol

The port `nodes` SHALL NOT declare the metadata a node opens its tunnel with, and the port `secrets` SHALL NOT declare
the size of the key of the store's cipher. The metadata SHALL be written once, in a package that only the core's side
of the tunnel and the node import; the size SHALL be declared by the adapter of the store, and the installer SHALL be
given it.

#### Scenario: Pipeline: Only the two sides of the tunnel import its metadata

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/tunnel` in `internal/nodes` and in `internal/agent`

#### Scenario: Pipeline: A node that opens its tunnel with its name and key is reached

- **WHEN** a node opens its tunnel with its name and the key whose hash the store keeps under its name
- **THEN** the core reaches it under that name

#### Scenario: Pipeline: The installer generates the store's key of the size it is given

- **WHEN** the installer writes a new `.env` and is given the size of the store's key
- **THEN** `DUQ_STORE_KEY` is twice that many hexadecimal digits

### Requirement: Every kind of an input has every part in its one entry

The table of the kinds of an input SHALL hold, in the one entry of each kind, what precedes the step of a turn of
that kind together with the kind's other parts; an entry that leaves out a part SHALL NOT build.

#### Scenario: Pipeline: An entry of a kind that leaves out a part does not build

- **WHEN** an entry of the table of the kinds of an input names fewer parts than an entry holds
- **THEN** the core is not built
