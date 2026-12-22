## REMOVED Requirements

### Requirement: The name of a secret is built in one place

**Reason**: Its scenario `Pipeline: The names of the secrets are the stored ones` demands a test that compares five
constants with their copies and shows nothing.

**Migration**: Replaced by `The name of a secret is built by internal/secrets alone`, which keeps the text and the
scenario verified on production.

## ADDED Requirements

### Requirement: The name of a secret is built by internal/secrets alone

The name `<kind>/<name>` of a secret SHALL be built only by the functions of `internal/secrets`. What the store keeps
of a node's key SHALL be computed only by `internal/nodes`.

#### Scenario: A node connects after the names moved

- **WHEN** the new version is deployed
- **THEN** the server's node is connected, and `/engine` offers the engines
