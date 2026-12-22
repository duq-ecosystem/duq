## MODIFIED Requirements

### Requirement: The core greets in the configured default channel
The core SHALL read `DUQ_DEFAULT_CHANNEL`, which `deploy/.env.example` sets to `telegram`, and SHALL refuse to
start, with the status 1 and one error line naming the variable, when it is absent or names no registered channel
adapter.

#### Scenario: Pipeline: The core refuses an unknown default channel
- **WHEN** the core starts with `DUQ_DEFAULT_CHANNEL=nothing`
- **THEN** it exits with the status 1 and
  `duq: DUQ_DEFAULT_CHANNEL: unknown channel "nothing": one of telegram`
