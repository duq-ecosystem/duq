## ADDED Requirements

### Requirement: A rule of the connectors is written once

The state a tool keeps over a refresh and whether Duq connects a server of the registry SHALL be decided in
`internal/connectors/manager` alone. An adapter of the connectors SHALL hold no such rule, and a port SHALL carry no
value that its adapter must complete or that the application must take apart.

#### Scenario: Pipeline: A store keeps the states it is given

- **WHEN** the contract suite of the tools' store sets tools whose states differ from the kept ones
- **THEN** the store holds exactly the states given, for the store of Postgres and the store in memory

#### Scenario: Pipeline: A refresh keeps the state of an unchanged tool

- **WHEN** the manager refreshes a server whose tool `a` is kept `free` and unchanged, and whose tool `b` changed
- **THEN** the store is given `a` as `free` and `b` as `asks`

#### Scenario: The owner's connectors work as before

- **WHEN** the new version is deployed, and the owner sends `/connectors`, turns a tool off and on, and has a tool
  of a connected server called
- **THEN** the list, the cards and the answers are as before
