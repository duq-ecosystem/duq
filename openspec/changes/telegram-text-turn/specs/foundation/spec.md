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
  `127.0.0.1`, `DUQ_TELEGRAM_API_URL` points to the Telegram double, and `DUQ_NODE_ENGINE_DIR` is a temporary
  directory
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

### Requirement: Core reports health
`GET /health` SHALL return, with content type `application/json`, a JSON object with exactly three fields: `version`
(the build revision), `postgres`, and `nats` (booleans). `postgres` is true when a ping to Postgres made for this
request succeeds. `nats` is true when the bus connection is established at the moment of the request. The status SHALL
be 200 when both are true and 503 otherwise. The result SHALL NOT be cached.

#### Scenario: Health with both dependencies reachable
- **GIVEN** the core built with revision `R`, started with a reachable Postgres and a reachable NATS
- **WHEN** a client requests `GET /health`
- **THEN** the status is 200 and the body is the JSON object `{"version":"R","postgres":true,"nats":true}`

#### Scenario: Health with Postgres unreachable
- **GIVEN** a running core with a reachable NATS, whose Postgres became unreachable after the core started
- **WHEN** a client requests `GET /health`
- **THEN** the status is 503, `postgres` is false, and `nats` is true

#### Scenario: Health with the bus unreachable
- **GIVEN** the core started with `DUQ_NATS_URL` pointing to a closed port and a reachable Postgres
- **WHEN** a client requests `GET /health`
- **THEN** the core has written the `listening` line, the status is 503, `postgres` is true, and `nats` is false

### Requirement: Core checks itself from the command line
`duq healthcheck` SHALL read `DUQ_HTTP_ADDR` only, send `GET /health` to that port on the address's host (on
`localhost` when the host part is empty), and exit with code 0 when the status is 200 and with code 1 otherwise. It
SHALL print nothing on success and one line `duq: <cause>` to standard error on failure.

#### Scenario: Healthcheck of a healthy core
- **GIVEN** a running core whose `GET /health` returns 200
- **WHEN** `duq healthcheck` is run with `DUQ_HTTP_ADDR` set to the `addr` of the core's `listening` line
- **THEN** it exits with code 0 and prints nothing

#### Scenario: Healthcheck of an unhealthy core
- **GIVEN** a running core whose Postgres became unreachable after the core started
- **WHEN** `duq healthcheck` is run with `DUQ_HTTP_ADDR` set to the `addr` of the core's `listening` line
- **THEN** it exits with code 1
- **AND** standard error is `duq: health status 503`

#### Scenario: Healthcheck with nothing listening
- **WHEN** `duq healthcheck` is run with `DUQ_HTTP_ADDR` pointing to a closed port
- **THEN** it exits with code 1
- **AND** standard error is one line that starts with `duq: ` and contains that port

### Requirement: Node installs itself as a host service
`duq-node install --env-file <absolute path>` SHALL write the systemd unit `duq-node.service` (mode 0644, replacing
an existing one) into `/etc/systemd/system` or the directory given by `--unit-dir`, then run `systemctl` with
`daemon-reload`, `enable duq-node`, and `restart duq-node`. The unit SHALL run the executable that ran `install` as
user `root`, with the given environment file, start at boot, restart whenever the node exits, and count as started
only when the node reports readiness.

#### Scenario: Node installs its service
- **GIVEN** an existing environment file at an absolute path, an empty unit directory, and a `systemctl` that succeeds
- **WHEN** `duq-node install --env-file <path> --unit-dir <dir>` is run
- **THEN** `<dir>/duq-node.service` exists with `ExecStart` equal to the path of the executable that was run,
  `EnvironmentFile` equal to `<path>`, `User=root`, `Type=notify`, `NotifyAccess=main`, `TimeoutStartSec=infinity`,
  `Restart=always`, and `WantedBy=multi-user.target`
- **AND** `systemctl` was called with `daemon-reload`, then `enable duq-node`, then `restart duq-node`
- **AND** the exit code is 0

### Requirement: Master is deployed and verified
After the image of commit `H` is published, and only while `H` is still the head of `master`, the pipeline SHALL
deploy that image, by its hash tag, to the production server named by the repository's deployment secrets, reinstall
the node service from it with `duq-node install`, and verify on that server that `GET /health` and
`GET /nodes/<DUQ_NODE_NAME>` both return 200 with `version` equal to `H`. The run SHALL fail when any step or
verification fails. Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the run's deployment job is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`
