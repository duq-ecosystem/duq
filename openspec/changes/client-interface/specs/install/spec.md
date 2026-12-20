## REMOVED Requirements

### Requirement: The installer asks for the public address
**Reason**: The address could be left empty and was followed by a question about who serves it. Every installation
has an address now, and Duq serves it.
**Migration**: "The installer asks for the address of Duq".

### Requirement: Duq serves its public address, or the owner's web server does
**Reason**: Serving the address by another web server is removed.
**Migration**: "Duq serves its address itself"; a web server that holds the ports 80 and 443 leaves them.

## ADDED Requirements

### Requirement: The installer asks for the address of Duq

After the engine's questions the installer SHALL ask `Address of Duq` unless `.env` holds one, and keep the answer
as `DUQ_PUBLIC_URL`. An installation needs no domain: on a machine with a public IP address the question SHALL
offer `https://<that address>`, which Enter accepts. Any other answer than `https://<host>` without a path SHALL be
asked for again. With no input and no kept address the installer SHALL take the offered address, and fail with
`Duq needs its address: run the install command and give it.` when there is none to offer.

#### Scenario: The owner gives the installation its address
- **WHEN** the owner runs the install command on production and gives the installation's domain
- **THEN** `.env` holds `DUQ_PUBLIC_URL` with that address, and the stack is up

#### Scenario: Pipeline: A machine with a public address needs no domain
- **GIVEN** a machine whose address to the internet is `203.0.113.7`
- **WHEN** the owner presses Enter at `Address of Duq`, and, on another run, the installer runs with no input
- **THEN** `.env` holds `DUQ_PUBLIC_URL=https://203.0.113.7` in both

#### Scenario: Pipeline: A machine without a public address is asked for one
- **GIVEN** a machine whose address to the internet is `10.0.0.5`
- **WHEN** the owner presses Enter, then answers `https://duq.example`
- **THEN** the question is asked twice with nothing offered, and `.env` holds `DUQ_PUBLIC_URL=https://duq.example`

#### Scenario: Pipeline: An address that is not one is asked for again
- **WHEN** the owner answers nothing, then `duq.example`, then `https://duq.example/x`, then `https://duq.example`
- **THEN** the question is asked four times, and `.env` holds `DUQ_PUBLIC_URL=https://duq.example`

#### Scenario: Pipeline: An installation with an address is not asked
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=https://duq.example`
- **WHEN** the installer runs, with input and without
- **THEN** the question is not asked, and the installer ends without an error

#### Scenario: Pipeline: A deployment of an installation without an address fails
- **GIVEN** an installation whose `.env` holds `DUQ_PUBLIC_URL=`, on a machine without a public address
- **WHEN** the installer runs with no input
- **THEN** it fails with `Duq needs its address: run the install command and give it.` and starts nothing

#### Scenario: Pipeline: The variables of the removed choice are dropped
- **GIVEN** `.env` with `DUQ_PUBLIC_URL=https://duq.example`, `DUQ_PUBLIC_EDGE=false` and `DUQ_PUBLIC_PORT=8081`
- **WHEN** the installer runs
- **THEN** the `.env` it writes has neither `DUQ_PUBLIC_EDGE` nor `DUQ_PUBLIC_PORT`

### Requirement: Duq serves its address itself

The stack SHALL always run the service `edge`, Caddy, which listens on the ports 80 and 443, obtains the
certificate of the address's host, a name or an IP address alike, and forwards every request to the core's public
port. There SHALL be no other
way to serve the address, and the core's public port SHALL NOT be published on the machine.

#### Scenario: Duq obtains the certificate of its address
- **GIVEN** the production installation with its address and the ports 80 and 443 free
- **WHEN** the install command runs
- **THEN** it ends without an error, and `https://<address>/oauth/client.json` answers from another machine with a
  certificate of that name

#### Scenario: Pipeline: The edge is in every stack
- **GIVEN** `.env` with `DUQ_PUBLIC_URL=https://duq.example`, for each engine
- **WHEN** `docker compose config` is read
- **THEN** it names the service `edge` with the ports 80 and 443, a Caddy configuration of the site `duq.example`
  that forwards to `duq:8081` and asks Let's Encrypt for a certificate of the profile `shortlived`, and a health
  check that requests `https://duq.example/oauth/client.json`, and publishes no port 8081

### Requirement: The installer says when the address cannot be served

Before it starts a stack whose `edge` does not run, the installer SHALL stop with
`Duq serves <address> itself and needs the ports 80 and 443 free; port <n> is taken.` when one of them is taken.
The installer SHALL end with an error when the service `edge` does not become healthy.

#### Scenario: Pipeline: A taken port stops the installer
- **GIVEN** a configuration with `https://duq.example`, no running `edge`, and the port 443 taken
- **WHEN** the installer runs
- **THEN** it ends with `Duq serves https://duq.example itself and needs the ports 80 and 443 free; port 443 is taken.`
  and starts nothing

#### Scenario: Pipeline: A running edge is not checked against itself
- **GIVEN** an installation whose `edge` runs
- **WHEN** the installer runs again
- **THEN** the ports are not checked
