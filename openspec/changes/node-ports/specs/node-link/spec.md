## REMOVED Requirements

### Requirement: The ports Installation and Readiness of the node
**Reason**: `node.Installation` and `node.Readiness` are interfaces of one method each, with one implementation and
one caller each; the node's application asks one call of each, which a function gives.
**Migration**: `The node's application is given two functions of the machine` holds what the application asks and
the scenario of a failed readiness.

## ADDED Requirements

### Requirement: The node's application is given two functions of the machine

`node.NewService` SHALL take, after the node's `nodes.Name`, the revision and the log, two functions, and
`internal/node` SHALL declare no interface for them: the switch of the installation's engine and the readiness,
which `cmd/duq-node` gives of `internal/node/host`. A failed readiness SHALL end the node with
`readiness notification: <error>`. `node.Run` takes the node's `nodes.Key` and returns `ErrRefused` for a refused
key.

#### Scenario: Pipeline: A node whose readiness fails ends with its error
- **GIVEN** the node's application with a readiness that fails with `no socket`
- **WHEN** the core accepts the node's tunnel
- **THEN** `Run` returns an error whose text is `readiness notification: no socket`, and opens no second tunnel
