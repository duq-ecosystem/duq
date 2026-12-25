## ADDED Requirements

### Requirement: The installer provisions and installs duq nest
The installer SHALL provision `DUQ_NEST_KEY` with the core via `duq nest --key --tls-pin`, start the stack, and install and start `duq-nest.service` via `duq nest install --env-file .env`. When upgrading an installation that still has `DUQ_NODE_NAME` in `.env`, it SHALL also retire the legacy server node from the core (`duq node --remove --name <legacy>`).

#### Scenario: Install starts the stack and the nest service
- **WHEN** `duq install` runs with valid configuration
- **THEN** it provisions `DUQ_NEST_KEY` via `duq nest --key --tls-pin`
- **AND** runs `duq nest install --env-file .env`
- **AND** `duq-nest.service` is installed without copying `duq-node`
