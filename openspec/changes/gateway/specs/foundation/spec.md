## MODIFIED Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres, NATS, the gateway and the core, the core after the gateway is
healthy, and SHALL return exit code 0 only after all four report healthy. The core's HTTP port SHALL be published on
`127.0.0.1:${DUQ_HTTP_PORT}` and the NATS client port on `127.0.0.1:${DUQ_NATS_PORT}` only. Postgres and the gateway
SHALL NOT be published on the host.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the install directory of the production server, whose `.env` the install command made from
  `.env.example`, naming the image of the commit `H`
- **WHEN** `docker compose up -d --wait` is run there, and the node is running
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the core's and the NATS published ports bound to `127.0.0.1` only,
  and no published port for Postgres and the gateway
- **AND** a text message of the owner in Telegram is answered
- **AND** after `docker compose exec duq duq login`, a text message of the owner is answered, also after
  `docker compose down` followed by `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists
