## ADDED Requirements

### Requirement: The core's composition root is built whole and demands only what it uses

The core SHALL demand of its environment only the variables its engine uses, and SHALL build every part before a
part that needs it, with no field assigned after construction to close a cycle.

#### Scenario: Pipeline: A core on an engine without a runtime starts without the runtime's variables

- **WHEN** the core is started with an engine that has no runtime and without `DUQ_ENGINE_COMMAND` and
  `DUQ_ENGINE_DIR`
- **THEN** it reaches the opening of the database, and creates no directory

#### Scenario: The owner is answered and signs in to a server as before

- **WHEN** the new version is deployed, the owner sends a message, and connects a server that asks for a sign-in
- **THEN** Duq answers, and tells the owner the end of the sign-in
