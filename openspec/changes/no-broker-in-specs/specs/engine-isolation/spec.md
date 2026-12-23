## MODIFIED Requirements

### Requirement: The runtime's container holds nothing of Duq, verified on the stack
The service `engine` SHALL be given no address or password of the database, no `DUQ_STORE_KEY` and no key of a
channel, a provider or a node, and SHALL be on a network of its own with the core, with no route to Postgres.

#### Scenario: The runtime's container holds nothing of Duq
- **GIVEN** the production installation with the engine `claude`
- **WHEN** `docker compose exec engine env` is read, and the names `duq` and `postgres` are resolved inside the
  service `engine`
- **THEN** the environment holds only the variables `DUQ_ENGINE*` of Duq, and the first name resolves and the other
  does not
