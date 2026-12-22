## Why

On a fresh machine the installer's step `Database` can end with `✗ Database` and
`duq: DUQ_POSTGRES_DSN: database unreachable: … connect: connection refused`, from the first command it runs in the
core's container, `duq credential --status`. The pipeline met it twice in `test/compose`
(`TestCtrlCAtTheTokenFieldEndsTheInstaller`): once as a hang of ten minutes, while the test's helper still held the
terminal open, and once, after that helper was fixed, as this screen.

The cause is the health check of the service `postgres`. On the first start of an empty data directory the image's
entrypoint initialises it with a temporary server that listens on the Unix socket alone, stops it, and only then
starts the server that listens on port 5432. `pg_isready` without a host asks over the socket, so the service is
healthy while that temporary server runs; `docker compose run` starts the core then, and the core, which connects
over TCP to `postgres:5432`, is refused. Measured on the same machine, eight fresh stacks at once, each of the real
`deploy/compose.yaml`, `up -d --wait postgres` and one TCP probe right after it: 4 of 40 were refused before the
change, 0 of 80 after it. A fresh container polled by both checks shows the window: the socket answers, TCP does
not, then neither while the temporary server stops, then both.

## What Changes

- The health check of `postgres` asks over TCP, at `127.0.0.1` in its container, as the core connects:
  `pg_isready -h 127.0.0.1 -U duq -d duq`. The temporary server of the initialisation listens on no TCP address, so
  the service is healthy only once the server the core reaches is up.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: the database is healthy once the core can connect to it.

## Impact

Code: `deploy/compose.yaml` (the health check of `postgres`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No retry of the connection in the installer or in the core, and no wait: the health check the stack already has
  is made to ask what the core uses.
- No change of the timing of the health checks: the requirement `Health checks are frequent only at start` stands.
