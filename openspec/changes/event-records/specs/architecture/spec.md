## ADDED Requirements

### Requirement: The stored form of an event is declared where it is stored

An event of the journal SHALL be a struct of `internal/agent` whose fields and JSON names are declared there; it
SHALL embed or hold no struct of `internal/approval` and no value type of `internal/channel`.

#### Scenario: Pipeline: The events read what was stored before

- **WHEN** the events `approval.requested`, `approval.shown` and `approval.decided` are folded from the JSON the
  present version stores, given as literal text in the test
- **THEN** the state is the same as today's, and storing the same facts again gives the same JSON

#### Scenario: An approval asked before the deployment is decided after it

- **WHEN** a tool call waits for the owner's approval, the new version is deployed, and the owner presses Approve
- **THEN** the tool runs and Duq answers
