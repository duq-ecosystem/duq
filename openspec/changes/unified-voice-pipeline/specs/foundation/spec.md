## MODIFIED Requirements

### Requirement: Compose stack includes the voice service and configuration variables

`deploy/compose.yaml` SHALL define service `voice` (`P-7`, running `${DUQ_IMAGE:?}` with entrypoint `/opt/duq-voice/.venv/bin/python -m duq_voice`, `cap_drop: [ALL]`, `no-new-privileges:true`, network `voice` alone) and connect `duq` (`P-1`) to `voice` (`DUQ_VOICE_ADDR: voice:9094`) while publishing `${DUQ_NODES_PORT:?}:9090` (TLS+SPKI) and keeping `DUQ_HTTP_PORT` on loopback. `deploy/.env.example` SHALL declare `DUQ_VOICE_MAX_BYTES`.

#### Scenario: Pipeline: Stack configuration exposes no Postgres or public ports on voice service
- **GIVEN** `deploy/compose.yaml`
- **WHEN** the `voice` service definition is parsed
- **THEN** it has zero `ports:`, connects only to network `voice`, and receives no `DUQ_POSTGRES_*` or `DUQ_STORE_KEY` variables
