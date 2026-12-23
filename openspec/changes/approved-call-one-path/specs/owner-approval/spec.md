## ADDED Requirements

### Requirement: An approved call passes the gate by the path of every call
`ExecuteApproved` SHALL run an approved call by the code a model's call passes: the gate's view of the provider's
tools resolves the name to a tool, compacts the arguments and calls the tool. Only the decision of a call with
consequences differs: a model's call is recorded as pending, an approved one runs. A tool the provider no longer
offers SHALL be answered as an unknown tool, and the provider SHALL NOT be called.

#### Scenario: Pipeline: An approved call passes the gate as every call does
- **GIVEN** a gate wrapping a tool provider that offers `delete_note` (`Consequences` true)
- **WHEN** `ExecuteApproved` is given `delete_note` with `{ "path": "old.md" }`, and then `drop_db`
- **THEN** the provider is called once, for `delete_note` with `{"path":"old.md"}`, and the second call returns the
  result of an unknown tool that names `drop_db`
