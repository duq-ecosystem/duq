## MODIFIED Requirements

### Requirement: The core is given the name of the server's node

The core SHALL read the loopback listen address of the server's nest from `DUQ_NEST_ADDR` and SHALL NOT start without it. The stack SHALL give the core `DUQ_NEST_ADDR` in `deploy/compose.yaml`.

#### Scenario: The core does not start without the node's name
- **WHEN** the core starts with no `DUQ_NEST_ADDR` in its environment
- **THEN** it exits with a non-zero status and names `DUQ_NEST_ADDR`
