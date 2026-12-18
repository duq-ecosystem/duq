## MODIFIED Requirements

### Requirement: Scenarios are verified on production
Every scenario of a change SHALL be verified on the production installation against the real Telegram, engine
runtimes and model provider before the change is archived, a `Pipeline:` scenario by the pipeline run that deploys
it. A defect found there SHALL be fixed before the capability is done. Nothing in the repository SHALL imitate an
outside system; an in-memory implementation of the repository's own port is not one. The pipeline SHALL run unit
tests only and call no model and no platform.

#### Scenario: Change is verified on production before it is archived
- **GIVEN** a change whose code is deployed to the production installation
- **WHEN** the change is archived
- **THEN** every scenario of its spec delta has been observed on the production installation, with the real Telegram
  and the real engine of the scenario

#### Scenario: Repository holds no imitation of an outside system
- **WHEN** the repository is read
- **THEN** it holds no double, fake, stub or mock of Telegram, of an engine runtime, of a model provider, of systemd,
  of Docker or of any other system outside the repository, and no recording of their exchanges

#### Scenario: Pipeline: tests pass without credentials
- **GIVEN** a pipeline run that holds no Telegram token, no engine sign-in and no provider key
- **WHEN** it runs the tests
- **THEN** all tests pass and no test has called Telegram, an engine runtime, a model provider, a database or a bus
