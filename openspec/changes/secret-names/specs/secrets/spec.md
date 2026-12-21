## ADDED Requirements

### Requirement: The name of a secret is built in one place

The name `<kind>/<name>` of a secret SHALL be built only by the functions of `internal/secrets`. What the store keeps
of a node's key SHALL be computed only by `internal/nodes`.

#### Scenario: Pipeline: The names of the secrets are the stored ones

- **WHEN** the names of a channel `telegram`, an engine `native`, a node `home`, a connector `notion` and its sign-in
  are asked
- **THEN** they are `channel/telegram`, `engine/native`, `node/home`, `connector/notion` and `oauth/notion`

#### Scenario: Pipeline: The linter refuses a kind written elsewhere

- **WHEN** the linter runs
- **THEN** it refuses a string literal that begins a secret's name outside `internal/secrets`

#### Scenario: A node connects after the names moved

- **WHEN** the new version is deployed
- **THEN** the server's node is connected, and `/engine` offers the engines
