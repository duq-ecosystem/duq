## REMOVED Requirements

### Requirement: The installer asks for the public address
**Reason**: Duq has no public address.
**Migration**: None; a `.env` that holds `DUQ_PUBLIC_URL`, `DUQ_PUBLIC_HOST`, `DUQ_PUBLIC_EDGE` or
`DUQ_PUBLIC_PORT` is rewritten without them.

### Requirement: Duq serves its public address, or the owner's web server does
**Reason**: Duq has no public address, so nothing serves one.
**Migration**: None; the service `edge` and the profile `edge` are gone.

## ADDED Requirements

### Requirement: The installer asks nothing about an address

The installer SHALL ask no question about an address of Duq, the stack SHALL have no web server, and a `.env` of an
earlier version SHALL be rewritten without the variables of the public address.

#### Scenario: Pipeline: The variables of the public address are dropped
- **GIVEN** `.env` with `DUQ_PUBLIC_URL=https://duq.example`, `DUQ_PUBLIC_EDGE=true` and `COMPOSE_PROFILES=runtime,edge`
- **WHEN** the installer runs with no input
- **THEN** it asks nothing, the `.env` it writes holds no variable that begins with `DUQ_PUBLIC_`, and
  `COMPOSE_PROFILES` is `runtime`

#### Scenario: Pipeline: The stack has no web server
- **WHEN** `docker compose config` is read for each engine
- **THEN** no service `edge` is named, and no port 80, 443 or 8081 is published
