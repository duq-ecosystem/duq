## ADDED Requirements

### Requirement: The stack has no message broker, verified on the stack
`deploy/compose.yaml` SHALL have no service of a message broker, the core SHALL read no address of one, and no
package of the repository SHALL import a client of one.

#### Scenario: The stack runs without a message broker
- **GIVEN** the production installation made by the install command of this change
- **WHEN** `docker compose ps --format json` and `.env` are read, and the owner sends `hello`
- **THEN** the stack has no container of NATS, `.env` holds no `DUQ_NATS_URL`, `GET /health` returns
  `{"version":"<H>","postgres":true}`, and the owner is answered

#### Scenario: Pipeline: The linter refuses a client of a broker
- **WHEN** the linter checks a file that imports `github.com/nats-io/nats.go`
- **THEN** it fails

## REMOVED Requirements

### Requirement: The stack has no message broker

**Reason**: its scenario read the text of a file of the stack in a test; the owner wants no test of the deployment files.

**Migration**: the requirement `The stack has no message broker, verified on the stack` keeps every other scenario.
