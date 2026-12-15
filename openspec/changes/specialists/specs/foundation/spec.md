## MODIFIED Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres, NATS, and the core, and SHALL return exit code 0 only after all
three report healthy. The core's HTTP port SHALL be published on `127.0.0.1:${DUQ_HTTP_PORT}` and the NATS client port
on `127.0.0.1:${DUQ_NATS_PORT}`, on no other host address. Postgres SHALL NOT be published on the host.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the image built from the checkout with its commit hash `H` as revision, a Telegram double and an engine
  runtime double started by the test, and an environment file that equals `.env.example` except that `DUQ_IMAGE`
  names that image, the two port variables hold free ports, `DUQ_NODE_NATS_URL` points to the chosen NATS port on
  `127.0.0.1`, `DUQ_TELEGRAM_API_URL` points to the Telegram double, and `DUQ_NODE_ENGINE_DIR` and
  `DUQ_NODE_DOMAINS_DIR` are temporary directories
- **WHEN** `docker compose up -d --wait` is run with that file, and then the node taken from the image is started
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the core's and the NATS published ports bound to `127.0.0.1` only,
  and no published port for Postgres
- **AND** a text message of the owner given to the Telegram double is answered through it

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists
