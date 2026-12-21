## ADDED Requirements

### Requirement: Duq serves its public address itself, or the owner's web server does
With `DUQ_PUBLIC_EDGE=true` the stack SHALL run the service `edge`, Caddy, which listens on the ports 80 and 443,
obtains the certificate of the address's host and forwards every request to the core's public port. With `false`
the stack SHALL run no such service, and the installer SHALL print
`Forward https://<host>/oauth/ to http://127.0.0.1:<DUQ_PUBLIC_PORT>`. `duq switch` SHALL keep the choice.

#### Scenario: Pipeline: The installer puts the edge in the profiles when Duq serves the address
- **GIVEN** `.env` with `DUQ_ENGINE=antigravity`, `DUQ_PUBLIC_URL=https://duq.example` and `DUQ_PUBLIC_EDGE=true`
- **WHEN** the installer writes the configuration
- **THEN** `COMPOSE_PROFILES` is `runtime,edge` and `DUQ_PUBLIC_HOST` is `duq.example`

#### Scenario: The edge serves the public address
- **GIVEN** the production installation, whose owner answered that Duq serves its public address
- **WHEN** `https://<the production domain>/oauth/client.json` is requested from another machine
- **THEN** the service `edge` of the stack listens on the ports 80 and 443, and the answer is Duq's client document
  over the certificate of that domain

#### Scenario: Pipeline: The owner's web server is told where to forward
- **WHEN** the owner gives `https://duq.example` and answers that Duq does not serve it
- **THEN** the installer prints `Forward https://duq.example/oauth/ to http://127.0.0.1:8081`, and
  `COMPOSE_PROFILES` has no `edge`

#### Scenario: Pipeline: A switch of the engine keeps the edge
- **GIVEN** an installation with `DUQ_PUBLIC_EDGE=true` on the engine `native`
- **WHEN** `duq switch antigravity` runs
- **THEN** `COMPOSE_PROFILES` is `runtime,edge`

## REMOVED Requirements

### Requirement: Duq serves its public address, or the owner's web server does

**Reason**: its scenario `Pipeline: The edge is in the stack when Duq serves the address` demanded a test that
rendered `compose.yaml` with `docker compose config`; the owner wants no test of the deployment files.

**Migration**: the requirement `Duq serves its public address itself, or the owner's web server does` keeps its text
and every other scenario; the configuration half stays a pipeline scenario, and the service `edge` is seen on the
production installation by `The edge serves the public address`.
