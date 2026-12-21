## ADDED Requirements

### Requirement: The arguments of a tool are checked by one function

A call's arguments SHALL be checked against the tool's input schema by `internal/toolschema` alone, for a found
tool and for a managing tool of the connectors.

#### Scenario: Pipeline: A managing tool refuses an argument it does not take

- **WHEN** `connectors_remove` is called with `{"connector":"notion","force":true}`, with `{"connector":""}` and
  with `[]`
- **THEN** each call is answered with an error result that names what is wrong, and nothing is removed

#### Scenario: The model manages a connector as before

- **WHEN** the new version is deployed and the owner asks Duq to turn a tool of a connected server off and on
- **THEN** the cards appear and the tool's state changes
