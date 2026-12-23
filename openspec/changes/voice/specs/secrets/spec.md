## ADDED Requirements

### Requirement: secrets.NodesTLS names the nodes TLS keypair

`internal/secrets` SHALL provide `NodesTLS() Name` returning `"tls/nodes"`, sealed under `DUQ_STORE_KEY` like every other secret in `secrets`.

#### Scenario: Pipeline: NodesTLS returns tls/nodes
- **WHEN** `secrets.NodesTLS().String()` is called
- **THEN** it returns `"tls/nodes"`
