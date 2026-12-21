## ADDED Requirements

### Requirement: The application is made of parts with one duty each

The application SHALL be made of parts with one duty each: one keeps the journal and its fold, one takes what
arrives from the channels, one leads the approvals, one runs the turns, one greets a version. The application SHALL
name the approval gate by an interface it declares and SHALL be given the wrapping of a turn's tools; it SHALL NOT
import the discovery of tools.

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
