## MODIFIED Requirements

### Requirement: The application is built by agent.New
`agent.New` SHALL return the application of its parts and reach nothing outside them. Every error it fails with SHALL
begin with `agent: `: `agent: no <field>` for an absent `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity` or
`Version.Notes`, `agent: two channels named "<name>"`, `agent: the default channel "<name>" is not one of its
channels`, `agent: the default channel <name> does not support approvals`, and `agent: two commands named "<name>"`.

#### Scenario: Pipeline: The agent is not built without a required part
- **GIVEN** the parts of an agent, each of `Log`, `Engine`, `Gate`, `Tools`, `Journal`, `Identity`, `Version.Notes`
  absent in turn
- **WHEN** `agent.New` is called
- **THEN** it fails each time with `agent: no ` followed by the name of the absent field
