## MODIFIED Requirements

### Requirement: Connections are kept in Postgres

The connected servers, what a package server is run from and the variables it declares, and the definitions and
states of the tools SHALL be kept in the tables `connectors` and `connector_tools`, and SHALL be the same after a
restart of the core.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **WHEN** the contract suite of the connectors' store runs against the adapter of Postgres
- **THEN** every case passes

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with its tools `free`
- **WHEN** the stack is started again
- **THEN** `/connectors` lists `context7` with its tools `free`

#### Scenario: Pipeline: A package and its variables are kept
- **GIVEN** a connector with the package npm `@example/notes` `1.2.0`, the argument `serve` and the variable `A`
- **WHEN** it is added to the store and read again
- **THEN** it has the same package, argument and variable, the transport `stdio` and no address
