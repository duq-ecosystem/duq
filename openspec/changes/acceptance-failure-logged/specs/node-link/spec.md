## ADDED Requirements

### Requirement: A node that fails its acceptance is logged

When a node fails the call `Accepted` of a tunnel the core accepted, the core SHALL log one record at the level
error, `node not accepted`, with the attributes `node`, the node's name, and `error`, and SHALL close the tunnel.

#### Scenario: Pipeline: A node that fails the acceptance is logged and its tunnel is closed

- **GIVEN** a node `alpha` whose service fails `Accepted` with `readiness notification: no socket`
- **WHEN** it opens a tunnel with the key the core keeps the hash of
- **THEN** the core logs one record at the level error, `node not accepted`, with `node` `alpha` and an `error` that
  holds that text, the tunnel is closed, and a request to `alpha` fails as to a node that is not connected
