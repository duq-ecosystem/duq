## ADDED Requirements

### Requirement: Compose stack includes the voice service and configuration variables

`deploy/compose.yaml` SHALL define service `voice` (`P-7`, `DUQ_VOICE_IMAGE`, `cap_drop: [ALL]`, `no-new-privileges:true`, network `voice` alone) and connect `duq` (`P-1`) to `voice` while publishing `${DUQ_NODES_PORT:?}:9090` (TLS+SPKI) and keeping `DUQ_HTTP_PORT` on loopback. `deploy/.env.example` SHALL declare the voice variables.

#### Scenario: Pipeline: Stack configuration exposes no Postgres or public ports on voice service
- **GIVEN** `deploy/compose.yaml`
- **WHEN** the `voice` service definition is parsed
- **THEN** it has zero `ports:`, connects only to network `voice`, and receives no `DUQ_POSTGRES_*` or `DUQ_STORE_KEY` variables
