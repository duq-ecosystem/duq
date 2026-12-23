## ADDED Requirements

### Requirement: A rule of the connectors is written in the manager alone

Which state a tool without a decision has, which tools of a server's list Duq offers, when a list is read again
and whether Duq connects a server of the registry SHALL be decided in `internal/connectors/manager` alone. An
adapter of the connectors SHALL hold no such rule, and a port SHALL carry no value that its adapter must complete
or that the application must take apart.

#### Scenario: Pipeline: A store keeps the decisions it is given and no other
- **WHEN** the contract suite of the connectors' store sets a state for two names of a connector, and lists
- **THEN** the store holds exactly those two decisions, for the store of Postgres and the store in memory

## REMOVED Requirements

### Requirement: A rule of the connectors is written once

**Reason**: Its rule of the state a tool keeps over a refresh has no refresh and no comparison to decide.
**Migration**: `A rule of the connectors is written in the manager alone`.
