## ADDED Requirements

### Requirement: The events of a kept call belong to no turn

The journal SHALL hold two events that belong to no turn, with a null `turn` and no `origin`: `command.kept`, whose
data holds the `id`, the `channel`, the `address` and the `command` of a call a command of the core kept, and
`command.ended`, whose data holds the `id` of a kept call whose command returned. The fold SHALL hold the kept
calls without an end, in the order of the journal; the model SHALL be given nothing of them.

#### Scenario: Pipeline: The events of a kept call are read as they are stored
- **WHEN** a `command.kept` of `example:8`, then the events `command.kept` with the data
  `{"id":"example:7","channel":"example","address":"4242","command":"probe"}` and `command.ended` with the data
  `{"id":"example:7"}`, given as literal text in the test, are folded
- **THEN** the state holds one kept call, `example:8`, the context of the model is as it was, and storing the same
  facts again gives the same JSON

## MODIFIED Requirements

### Requirement: The application is made of parts with one duty each

The application SHALL be made of parts with one duty each: one keeps the journal and its fold, one takes what
arrives from the channels and runs nothing, one runs the commands of the core, one leads the approvals, one runs
the turns, one greets a version. The application SHALL name the approval gate by an interface it declares and
SHALL be given the wrapping of a turn's tools; it SHALL NOT import the discovery of tools.

#### Scenario: Pipeline: The application is not built without the wrapping of a turn's tools

- **WHEN** the application is built from parts without the wrapping of a turn's tools
- **THEN** it is not built, with the error `agent: no Tools`

#### Scenario: Pipeline: The application does not import the discovery of tools

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/discovery` anywhere but `cmd/duq`

#### Scenario: The owner talks to Duq, approves an action and runs a command as before

- **WHEN** the owner sends a message, asks for a tool of a connected server that asks and approves its card, and
  sends `/connectors`
- **THEN** the message is answered, the answer follows the approval, and the connectors are listed
