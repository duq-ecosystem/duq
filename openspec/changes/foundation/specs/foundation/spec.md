## MODIFIED Requirements

### Requirement: Every HTTP request has an identifier
For every HTTP request the core SHALL generate a request identifier of 32 lowercase hexadecimal characters and return
it in the response header `X-Request-Id`. Before the response is sent it SHALL write to standard output one JSON line
with `"msg":"http request"` and the fields `request_id`, `method`, `path`, and `status` (200 when the handler set
none), except for a `GET /health` answered with 200, which SHALL write no line. An `X-Request-Id` header sent by the
client SHALL be ignored.

#### Scenario: Request identifier is returned and logged
- **GIVEN** a running core and no node named `ghost`
- **WHEN** a client requests `GET /nodes/ghost` with the header `X-Request-Id: client-value`
- **THEN** the response header `X-Request-Id` matches `^[0-9a-f]{32}$`
- **AND** standard output contains a JSON line with `msg` equal to `http request`, `request_id` equal to that header,
  `method` equal to `GET`, `path` equal to `/nodes/ghost`, and `status` equal to the response status

#### Scenario: Healthy health request is not logged
- **GIVEN** a running core with both dependencies reachable
- **WHEN** a client requests `GET /health` and gets 200, and then requests `GET /nodes/ghost`
- **THEN** the first `http request` line on standard output has `path` equal to `/nodes/ghost`

#### Scenario: Failed health request is logged
- **GIVEN** a core that was started and whose Postgres then became unreachable
- **WHEN** a client requests `GET /health`
- **THEN** standard output contains a JSON line with `msg` equal to `http request`, `path` equal to `/health`, and
  `status` equal to 503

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

#### Scenario: Pipeline: deployment key runs nothing but a deployment
- **WHEN** the deployment job connects to the production server with the deployment key and asks for the command `id`
- **THEN** the connection ends with a non-zero exit code and standard error equal to `deploy: not a commit hash`

## ADDED Requirements

### Requirement: Deployment takes a commit of master only
`deploy/deploy.sh <hash>` SHALL deploy the commit `<hash>` to the checkout it is in. It SHALL write
`deploy: not a commit hash` to standard error and exit with code 2, changing nothing, unless its only argument is 40
lowercase hexadecimal characters. It SHALL write `deploy: not a commit of master` and exit with code 2, starting
nothing, when that commit is not on the `master` branch of the checkout's `origin`.

#### Scenario: Deployment refuses an argument that is not a hash
- **WHEN** `deploy/deploy.sh 'id; reboot'` is run in a checkout
- **THEN** the exit code is 2 and standard error is `deploy: not a commit hash`
- **AND** the checkout's head is unchanged

#### Scenario: Deployment refuses a commit that is not on master
- **GIVEN** a checkout whose `origin` has a branch `side` with a commit `S` that is not on `master`
- **WHEN** `deploy/deploy.sh S` is run in the checkout
- **THEN** the exit code is 2 and standard error ends with `deploy: not a commit of master`
- **AND** the checkout's head is unchanged

### Requirement: Health checks are frequent only at start
Every service in `compose.yaml` SHALL be checked every second during the first 60 seconds after its container starts
and every 30 seconds after that, and SHALL count as unhealthy after 3 consecutive failed checks outside those first
60 seconds.

#### Scenario: Health check timing is applied
- **GIVEN** the stack started by `docker compose up -d --wait`
- **WHEN** the three containers are inspected
- **THEN** each reports a health check with interval 30 s, start period 60 s, start interval 1 s, timeout 5 s, and
  3 retries
