## ADDED Requirements

### Requirement: The table of models is checked at the start

The core SHALL refuse to start when a level of the table of models does not name a model for exactly the
registered engine adapters.

#### Scenario: Pipeline: A table that misses an adapter stops the core

- **GIVEN** a table of models whose level `default` names no model for a registered adapter
- **WHEN** the table is checked against the registered adapters
- **THEN** the check fails and names the level and the adapter

#### Scenario: The owner is answered after the deployment

- **WHEN** the new version is deployed and the owner sends a message
- **THEN** Duq answers
