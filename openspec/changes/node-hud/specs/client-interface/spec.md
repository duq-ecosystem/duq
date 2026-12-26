## ADDED Requirements

### Requirement: ClientService authenticates paired nodes alongside Telegram launch data

`ClientService` (`cmd/duq` launch validator) SHALL authenticate both `Authorization: tma <initData>` for the Telegram owner and `Authorization: node <id-or-name>:<DUQ_NODE_KEY>` verified in constant time against `secrets.Node(name)` for paired nodes.

#### Scenario: Pipeline: ClientService accepts valid paired-node key and rejects wrong or revoked keys
- **GIVEN** `launchValidator` with a paired node `"laptop"` (UUID `id`) and stored key hash in `secrets`
- **WHEN** requests arrive with `Authorization: node laptop:<key>`, `Authorization: node <id>:<key>`, a wrong key, and after removing `secrets.Node("laptop")`
- **THEN** both valid name and UUID credentials succeed, while the wrong key and revoked key return an error
