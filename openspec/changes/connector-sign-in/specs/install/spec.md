## ADDED Requirements

### Requirement: The installer asks for the public address

After the engine's questions the installer SHALL ask `Public address of Duq` unless `.env` holds an address, and
keep the answer as `DUQ_PUBLIC_URL`. The answer may be empty, and input that has ended SHALL be an empty answer; any
other answer than `https://<host>` without a path SHALL be asked for again. For an address the installer SHALL ask
`Does Duq serve this address itself?` and keep the answer as `DUQ_PUBLIC_EDGE`, `true` or `false`.

#### Scenario: The owner gives the installation its address
- **WHEN** the owner runs the install command on production and gives the installation's domain
- **THEN** `.env` holds `DUQ_PUBLIC_URL` with that address, and the stack is up

#### Scenario: Pipeline: An empty address asks nothing more
- **WHEN** the owner leaves `Public address of Duq` empty
- **THEN** `.env` holds `DUQ_PUBLIC_URL=` and `DUQ_PUBLIC_EDGE=false`, and the second question is not asked

#### Scenario: Pipeline: A deployment asks nobody and keeps the installation without an address
- **GIVEN** an installation whose `.env` has no `DUQ_PUBLIC_URL`
- **WHEN** the installer runs with no input, as a deployment runs it
- **THEN** it ends without an error, and `.env` holds `DUQ_PUBLIC_URL=` and `DUQ_PUBLIC_EDGE=false`

#### Scenario: Pipeline: An installation without an address is asked at the next run
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=`
- **WHEN** the owner runs the installer and answers `https://duq.example`, then that Duq does not serve it
- **THEN** `.env` holds `DUQ_PUBLIC_URL=https://duq.example`, and no other question was asked

#### Scenario: Pipeline: An installation with an address is not asked
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=https://duq.example` and `DUQ_PUBLIC_EDGE=true`
- **WHEN** the installer runs
- **THEN** neither question is asked

#### Scenario: Pipeline: A choice that is neither true nor false stops the installer
- **GIVEN** `.env` with `DUQ_PUBLIC_EDGE=yes`
- **WHEN** the installer or `duq switch` runs
- **THEN** it fails and names `DUQ_PUBLIC_EDGE`

#### Scenario: Pipeline: An address that is not one is asked for again
- **WHEN** the owner answers `duq.example`, then `https://duq.example/x`, then `https://duq.example`
- **THEN** the question is asked three times, and `.env` holds `DUQ_PUBLIC_URL=https://duq.example`

### Requirement: Duq serves its public address, or the owner's web server does

With `DUQ_PUBLIC_EDGE=true` the stack SHALL run the service `edge`, Caddy, which listens on the ports 80 and 443,
obtains the certificate of the address's host and forwards every request to the core's public port. With `false`
the stack SHALL run no such service, and the installer SHALL print
`Forward https://<host>/oauth/ to http://127.0.0.1:<DUQ_PUBLIC_PORT>`. `duq switch` SHALL keep the choice.

#### Scenario: Pipeline: The edge is in the stack when Duq serves the address
- **GIVEN** `.env` with `DUQ_ENGINE=antigravity`, `DUQ_PUBLIC_URL=https://duq.example` and `DUQ_PUBLIC_EDGE=true`
- **WHEN** the installer writes the configuration
- **THEN** `COMPOSE_PROFILES` is `runtime,edge` and `DUQ_PUBLIC_HOST` is `duq.example`
- **AND** `docker compose config` of that configuration names the service `edge` with the ports 80 and 443 and the
  command `caddy reverse-proxy --from duq.example --to duq:8081`

#### Scenario: Pipeline: The owner's web server is told where to forward
- **WHEN** the owner gives `https://duq.example` and answers that Duq does not serve it
- **THEN** the installer prints `Forward https://duq.example/oauth/ to http://127.0.0.1:8081`, and
  `COMPOSE_PROFILES` has no `edge`

#### Scenario: Pipeline: A switch of the engine keeps the edge
- **GIVEN** an installation with `DUQ_PUBLIC_EDGE=true` on the engine `native`
- **WHEN** `duq switch antigravity` runs
- **THEN** `COMPOSE_PROFILES` is `runtime,edge`
