## ADDED Requirements

### Requirement: The database is healthy once the core can connect to it
The service `postgres` SHALL be healthy only when its server accepts connections over TCP, as the core connects to
it; the server the image initialises an empty data directory with, which listens on no TCP address, SHALL NOT make it
healthy.

#### Scenario: Pipeline: The installer on a fresh machine never meets a database that refuses
- **GIVEN** an install directory whose Compose project has no volume yet
- **WHEN** the installer runs its step `Database`
- **THEN** the step ends with `✓ Database`, and no command it runs in the core's container fails with
  `database unreachable`
