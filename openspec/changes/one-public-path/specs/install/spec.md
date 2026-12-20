## ADDED Requirements

### Requirement: The installer asks one question about the public address

After the engine's questions the installer SHALL ask `Public address of Duq` unless `.env` holds an address, and
keep the answer as `DUQ_PUBLIC_URL`. The answer may be empty, and input that has ended SHALL be an empty answer; any
other answer than `https://<host>` without a path SHALL be asked for again. It SHALL ask nothing else about the
address.

#### Scenario: The owner gives the installation its address
- **WHEN** the owner runs the install command on production and gives the installation's domain
- **THEN** `.env` holds `DUQ_PUBLIC_URL` with that address, and the stack is up

#### Scenario: Pipeline: An empty address asks nothing more
- **WHEN** the owner leaves `Public address of Duq` empty
- **THEN** `.env` holds `DUQ_PUBLIC_URL=`, and `COMPOSE_PROFILES` has no `edge`

#### Scenario: Pipeline: A deployment asks nobody and keeps the installation without an address
- **GIVEN** an installation whose `.env` has no `DUQ_PUBLIC_URL`
- **WHEN** the installer runs with no input, as a deployment runs it
- **THEN** it ends without an error, and `.env` holds `DUQ_PUBLIC_URL=`

#### Scenario: Pipeline: An installation without an address is asked at the next run
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=`
- **WHEN** the owner runs the installer and answers `https://duq.example`
- **THEN** `.env` holds `DUQ_PUBLIC_URL=https://duq.example`, and no other question was asked

#### Scenario: Pipeline: An installation with an address is not asked
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=https://duq.example`
- **WHEN** the installer runs
- **THEN** the question is not asked

#### Scenario: Pipeline: The variable of the removed choice is dropped
- **GIVEN** `.env` with `DUQ_PUBLIC_EDGE=yes`, a variable of an earlier version
- **WHEN** the installer runs
- **THEN** it ends without an error, and the `.env` it writes has no `DUQ_PUBLIC_EDGE`

#### Scenario: Pipeline: An address that is not one is asked for again
- **WHEN** the owner answers `duq.example`, then `https://duq.example/x`, then `https://duq.example`
- **THEN** the question is asked three times, and `.env` holds `DUQ_PUBLIC_URL=https://duq.example`

### Requirement: Duq serves its public address itself

An installation with a public address SHALL run the service `edge`, Caddy, which listens on the ports 80 and 443,
obtains the certificate of the address's host and forwards every request to the core's public port; one without an
address SHALL run no such service. There SHALL be no other way to serve the address. `duq switch` SHALL keep it.

#### Scenario: Duq obtains the certificate of its address
- **GIVEN** the production installation with its address and the ports 80 and 443 free
- **WHEN** the install command runs
- **THEN** it ends without an error, and `https://<address>/oauth/client.json` answers from another machine with a
  certificate of that name

#### Scenario: Pipeline: The edge is in the stack when Duq serves the address
- **GIVEN** `.env` with `DUQ_ENGINE=antigravity` and `DUQ_PUBLIC_URL=https://duq.example`
- **WHEN** the installer writes the configuration
- **THEN** `COMPOSE_PROFILES` is `runtime,edge` and `DUQ_PUBLIC_HOST` is `duq.example`
- **AND** `docker compose config` of that configuration names the service `edge` with the ports 80 and 443 and the
  command `caddy reverse-proxy --from duq.example --to duq:8081`

#### Scenario: Pipeline: Nothing is forwarded by another web server
- **WHEN** the owner gives `https://duq.example`
- **THEN** the installer prints no line that begins with `Forward`, and `docker compose config` publishes no port
  of the core's public listener

#### Scenario: Pipeline: A switch of the engine keeps the edge
- **GIVEN** an installation with `DUQ_PUBLIC_URL=https://duq.example` on the engine `native`
- **WHEN** `duq switch antigravity` runs
- **THEN** `COMPOSE_PROFILES` is `runtime,edge`

### Requirement: The installer says when the address cannot be served

Before it starts a stack with an address whose `edge` does not run, the installer SHALL stop with
`Duq serves <address> itself and needs the ports 80 and 443 free; port <n> is taken.` when one of them is taken.
The service `edge` SHALL be healthy only when the address answers `/oauth/client.json` over HTTPS, and the installer
SHALL end with an error when it is not.

#### Scenario: Pipeline: A taken port stops the installer
- **GIVEN** a configuration with `https://duq.example`, no running `edge`, and the port 443 taken
- **WHEN** the installer runs
- **THEN** it ends with `Duq serves https://duq.example itself and needs the ports 80 and 443 free; port 443 is taken.`
  and starts nothing

#### Scenario: Pipeline: A running edge is not checked against itself
- **GIVEN** an installation whose `edge` runs
- **WHEN** the installer runs again
- **THEN** the ports are not checked

#### Scenario: Pipeline: The edge is healthy by its own address
- **WHEN** `docker compose config` of a configuration with `https://duq.example` is read
- **THEN** the health check of `edge` requests `https://duq.example/oauth/client.json`

## REMOVED Requirements

### Requirement: The installer asks for the public address
**Reason**: It asked a second question, whether Duq serves the address itself; there is one way now.
**Migration**: "The installer asks one question about the public address".

### Requirement: Duq serves its public address, or the owner's web server does
**Reason**: Serving the address through another web server is removed.
**Migration**: "Duq serves its public address itself"; the web server that holds the ports 80 and 443 leaves them.
